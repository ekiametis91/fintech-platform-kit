package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ErrRefreshTokenInvalid covers "not found" and "expired" — both mean
// the same thing to a caller: reject the request, make the client log
// in again.
var ErrRefreshTokenInvalid = errors.New("auth: refresh token invalid or expired")

// ErrRefreshTokenReused is returned by Rotate when a token that was
// already rotated away is presented again. That can only happen if a
// stolen refresh token and the legitimate one are both still circulating
// — this is the one case the caller must treat differently: do not just
// reject this single request, log the subject out of every device this
// family covers, because the store has already revoked the whole family
// by the time this error returns.
var ErrRefreshTokenReused = errors.New("auth: refresh token reuse detected, family revoked")

// RefreshStore is the storage-agnostic port a rotation scheme needs.
// Create starts a new family; Rotate both validates the presented token
// and atomically replaces it with a new one in the same family, so a
// caller never has two valid tokens for one family at once.
type RefreshStore interface {
	Create(ctx context.Context, subject string, ttl time.Duration) (token string, familyID uuid.UUID, err error)
	Rotate(ctx context.Context, token string, ttl time.Duration) (newToken, subject string, familyID uuid.UUID, err error)
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
}

// GenerateOpaqueToken returns a cryptographically random, URL-safe
// string suitable as a refresh token — deliberately not a JWT: a refresh
// token carries no claims a client should ever decode, only an opaque
// handle the store can look up.
func GenerateOpaqueToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("auth: generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

type refreshRecord struct {
	subject  string
	familyID uuid.UUID
	expires  time.Time
	used     bool
}

// InMemoryRefreshStore is a reference RefreshStore for tests and the
// example service — never production, since restarting the process loses
// every session.
type InMemoryRefreshStore struct {
	mu            sync.Mutex
	tokens        map[string]*refreshRecord
	revokedFamily map[uuid.UUID]bool
}

// NewInMemoryRefreshStore builds an empty InMemoryRefreshStore.
func NewInMemoryRefreshStore() *InMemoryRefreshStore {
	return &InMemoryRefreshStore{
		tokens:        make(map[string]*refreshRecord),
		revokedFamily: make(map[uuid.UUID]bool),
	}
}

func (s *InMemoryRefreshStore) Create(ctx context.Context, subject string, ttl time.Duration) (string, uuid.UUID, error) {
	token, err := GenerateOpaqueToken()
	if err != nil {
		return "", uuid.Nil, err
	}
	familyID := uuid.New()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[token] = &refreshRecord{
		subject:  subject,
		familyID: familyID,
		expires:  time.Now().Add(ttl),
	}
	return token, familyID, nil
}

func (s *InMemoryRefreshStore) Rotate(ctx context.Context, token string, ttl time.Duration) (string, string, uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, ok := s.tokens[token]
	if !ok {
		return "", "", uuid.Nil, ErrRefreshTokenInvalid
	}

	if record.used {
		// Someone is presenting a token that was already rotated away —
		// either a replay, or the real client racing a thief who stole
		// it earlier. Either way, the whole family is now suspect.
		s.revokeFamilyLocked(record.familyID)
		return "", "", uuid.Nil, ErrRefreshTokenReused
	}

	if s.revokedFamily[record.familyID] || time.Now().After(record.expires) {
		return "", "", uuid.Nil, ErrRefreshTokenInvalid
	}

	record.used = true

	newToken, err := GenerateOpaqueToken()
	if err != nil {
		return "", "", uuid.Nil, err
	}
	s.tokens[newToken] = &refreshRecord{
		subject:  record.subject,
		familyID: record.familyID,
		expires:  time.Now().Add(ttl),
	}
	return newToken, record.subject, record.familyID, nil
}

func (s *InMemoryRefreshStore) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revokeFamilyLocked(familyID)
	return nil
}

func (s *InMemoryRefreshStore) revokeFamilyLocked(familyID uuid.UUID) {
	s.revokedFamily[familyID] = true
}
