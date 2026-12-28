// Package elasticsearch is the reference implementation of
// ports.TransactionSearchRepository — wallet-ledger's CQRS read side
// (ADR 0008). It talks to Elasticsearch's plain REST API over
// net/http, deliberately not the official client library: one small
// file, no extra dependency tree, and every request this package
// builds is visible right here instead of behind a client's query
// builder. See this package's README for swapping it for MongoDB, the
// documented alternative, or removing CQRS from a project entirely.
package elasticsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/google/uuid"
)

// Client is a ports.TransactionSearchRepository backed by one
// Elasticsearch index.
type Client struct {
	baseURL    string
	index      string
	httpClient *http.Client
}

var _ ports.TransactionSearchRepository = (*Client)(nil)

// NewClient builds a Client. baseURL is Elasticsearch's own address
// (e.g. "http://localhost:9200"); index is the one index this service
// indexes transactions into (e.g. "wallet-ledger-transactions").
func NewClient(baseURL, index string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		index:      index,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

// document is this index's one document shape — a flat, JSON-tagged
// mirror of ports.TransactionView with every ID as a string, since
// Elasticsearch has no native UUID type.
type document struct {
	EntryID     string    `json:"entry_id"`
	WalletID    string    `json:"wallet_id"`
	OwnerID     string    `json:"owner_id"`
	Direction   string    `json:"direction"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	ReferenceID string    `json:"reference_id"`
	Description string    `json:"description"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func toDocument(v ports.TransactionView) document {
	return document{
		EntryID:     v.EntryID.String(),
		WalletID:    v.WalletID.String(),
		OwnerID:     v.OwnerID,
		Direction:   v.Direction,
		AmountCents: v.AmountCents,
		Currency:    v.Currency,
		ReferenceID: v.ReferenceID,
		Description: v.Description,
		OccurredAt:  v.OccurredAt,
	}
}

func (d document) toView() (ports.TransactionView, error) {
	entryID, err := uuid.Parse(d.EntryID)
	if err != nil {
		return ports.TransactionView{}, fmt.Errorf("elasticsearch: parse entry_id: %w", err)
	}
	walletID, err := uuid.Parse(d.WalletID)
	if err != nil {
		return ports.TransactionView{}, fmt.Errorf("elasticsearch: parse wallet_id: %w", err)
	}
	return ports.TransactionView{
		EntryID:     entryID,
		WalletID:    walletID,
		OwnerID:     d.OwnerID,
		Direction:   d.Direction,
		AmountCents: d.AmountCents,
		Currency:    d.Currency,
		ReferenceID: d.ReferenceID,
		Description: d.Description,
		OccurredAt:  d.OccurredAt,
	}, nil
}

// Index upserts view at document id view.EntryID.String() — indexing
// by a fixed, deterministic id (rather than letting Elasticsearch
// assign one) is what makes Index idempotent: redelivering the same
// domain event twice overwrites the same document instead of creating
// a duplicate, which is exactly the property internal/projector's
// at-least-once delivery needs (see its own doc comment and ADR 0008).
func (c *Client) Index(ctx context.Context, view ports.TransactionView) error {
	body, err := json.Marshal(toDocument(view))
	if err != nil {
		return fmt.Errorf("elasticsearch: marshal document: %w", err)
	}

	url := fmt.Sprintf("%s/%s/_doc/%s", c.baseURL, c.index, view.EntryID.String())
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("elasticsearch: build index request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("elasticsearch: index document: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("elasticsearch: index document: unexpected status %d: %s", resp.StatusCode, readBody(resp.Body))
	}
	return nil
}

// searchRequest is the small subset of Elasticsearch's Query DSL this
// adapter needs: an exact-match ("term") clause per filter field that
// was actually set.
type searchRequest struct {
	Size  int         `json:"size,omitempty"`
	Query searchQuery `json:"query"`
}

type searchQuery struct {
	Bool searchBool `json:"bool"`
}

type searchBool struct {
	Must []map[string]map[string]string `json:"must"`
}

type searchResponse struct {
	Hits struct {
		Hits []struct {
			Source document `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

// Search runs filter as a bool/must query of term clauses — every
// field in filter that is set narrows the result; WalletID is the one
// field a caller should always set (see
// ports.TransactionSearchFilter's own doc comment).
//
// Every clause targets a field's "<name>.keyword" multi-field, not
// "<name>" itself: this adapter never defines an explicit index
// mapping (part of staying a thin REST client with no mapping/DSL
// library), so every field lands through Elasticsearch's dynamic
// mapping as analyzed "text" — a "term" query against that analyzed
// field only matches a whole indexed token, not the original string,
// for any value containing a separator the standard analyzer splits
// on (every UUID and every reference_id in this kit's own fixtures
// does). The "<name>.keyword" multi-field Elasticsearch's dynamic
// template adds automatically alongside every text field is the
// unanalyzed exact-match target this query actually needs.
func (c *Client) Search(ctx context.Context, filter ports.TransactionSearchFilter) ([]ports.TransactionView, error) {
	must := []map[string]map[string]string{
		{"term": {"wallet_id.keyword": filter.WalletID.String()}},
	}
	if filter.Direction != "" {
		must = append(must, map[string]map[string]string{"term": {"direction.keyword": filter.Direction}})
	}
	if filter.ReferenceID != "" {
		must = append(must, map[string]map[string]string{"term": {"reference_id.keyword": filter.ReferenceID}})
	}

	size := filter.Limit
	if size <= 0 {
		size = 50
	}

	body, err := json.Marshal(searchRequest{Size: size, Query: searchQuery{Bool: searchBool{Must: must}}})
	if err != nil {
		return nil, fmt.Errorf("elasticsearch: marshal search request: %w", err)
	}

	url := fmt.Sprintf("%s/%s/_search", c.baseURL, c.index)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("elasticsearch: build search request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("elasticsearch: search: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("elasticsearch: search: unexpected status %d: %s", resp.StatusCode, readBody(resp.Body))
	}

	var parsed searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("elasticsearch: decode search response: %w", err)
	}

	views := make([]ports.TransactionView, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		view, err := hit.Source.toView()
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func readBody(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, 4096))
	return string(b)
}
