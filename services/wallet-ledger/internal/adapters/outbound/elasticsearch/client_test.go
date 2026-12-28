package elasticsearch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/elasticsearch"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/google/uuid"
)

func TestIndexSendsAPutToDocByID(t *testing.T) {
	entryID := uuid.New()
	walletID := uuid.New()

	var gotMethod, gotPath string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := elasticsearch.NewClient(server.URL, "wallet-ledger-transactions")
	view := ports.TransactionView{
		EntryID:     entryID,
		WalletID:    walletID,
		OwnerID:     "owner-1",
		Direction:   "credit",
		AmountCents: 1000,
		Currency:    "BRL",
		ReferenceID: "ref-1",
		Description: "deposit",
		OccurredAt:  time.Now().UTC(),
	}

	if err := client.Index(context.Background(), view); err != nil {
		t.Fatalf("Index: %v", err)
	}

	if gotMethod != http.MethodPut {
		t.Fatalf("method = %s, want PUT", gotMethod)
	}
	wantPath := "/wallet-ledger-transactions/_doc/" + entryID.String()
	if gotPath != wantPath {
		t.Fatalf("path = %s, want %s", gotPath, wantPath)
	}
	if gotBody["wallet_id"] != walletID.String() {
		t.Fatalf("body wallet_id = %v, want %s", gotBody["wallet_id"], walletID.String())
	}
	if gotBody["amount_cents"].(float64) != 1000 {
		t.Fatalf("body amount_cents = %v, want 1000", gotBody["amount_cents"])
	}
}

func TestIndexReturnsErrorOnNon2xxStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"disk full"}`))
	}))
	defer server.Close()

	client := elasticsearch.NewClient(server.URL, "idx")
	err := client.Index(context.Background(), ports.TransactionView{EntryID: uuid.New(), WalletID: uuid.New()})
	if err == nil {
		t.Fatal("Index: got nil error, want one reporting the 500")
	}
}

func TestSearchSendsBoolMustQueryAndParsesHits(t *testing.T) {
	walletID := uuid.New()
	entryID := uuid.New()

	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wallet-ledger-transactions/_search" {
			t.Errorf("path = %s, want /wallet-ledger-transactions/_search", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)

		resp := map[string]any{
			"hits": map[string]any{
				"hits": []map[string]any{
					{
						"_source": map[string]any{
							"entry_id":     entryID.String(),
							"wallet_id":    walletID.String(),
							"owner_id":     "owner-1",
							"direction":    "debit",
							"amount_cents": 500,
							"currency":     "BRL",
							"reference_id": "ref-2",
							"description":  "withdrawal",
							"occurred_at":  time.Now().UTC().Format(time.RFC3339),
						},
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := elasticsearch.NewClient(server.URL, "wallet-ledger-transactions")
	views, err := client.Search(context.Background(), ports.TransactionSearchFilter{WalletID: walletID, Direction: "debit"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	query, ok := gotBody["query"].(map[string]any)
	if !ok {
		t.Fatalf("request body has no query: %+v", gotBody)
	}
	boolQuery, ok := query["bool"].(map[string]any)
	if !ok {
		t.Fatalf("query has no bool clause: %+v", query)
	}
	must, ok := boolQuery["must"].([]any)
	if !ok || len(must) != 2 {
		t.Fatalf("want exactly 2 must clauses (wallet_id, direction), got %+v", boolQuery["must"])
	}

	if len(views) != 1 {
		t.Fatalf("got %d views, want 1", len(views))
	}
	if views[0].EntryID != entryID || views[0].WalletID != walletID || views[0].Direction != "debit" || views[0].AmountCents != 500 {
		t.Fatalf("got %+v", views[0])
	}
}

func TestSearchDefaultsLimitWhenNotSet(t *testing.T) {
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"hits": []any{}}})
	}))
	defer server.Close()

	client := elasticsearch.NewClient(server.URL, "idx")
	if _, err := client.Search(context.Background(), ports.TransactionSearchFilter{WalletID: uuid.New()}); err != nil {
		t.Fatalf("Search: %v", err)
	}

	if gotBody["size"].(float64) != 50 {
		t.Fatalf("size = %v, want default 50", gotBody["size"])
	}
}
