// Package singleuse issues a fictional gate code and accepts it once.
//
// The story is a lab door. A supervisor calls Issue. A reader calls Redeem.
// A second reader, including one who arrives in the same moment, is rejected.
// The store keeps a hash of the code, not the code.
//
// Consume is the whole trick: it reports whether this caller won the single
// unused slot. A SQL system expresses that as one conditional update
// ("SET used_at WHERE used_at IS NULL"). The memory store here does the same
// check-and-set under its lock. This file is an illustration for a portfolio.
// It is not an enrollment implementation from a product.
package singleuse

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// ErrRejected means the code is unknown, expired, or already used.
var ErrRejected = errors.New("code rejected")

type record struct {
	expires time.Time
	used    bool
}

// Store is an in-memory set of code hashes.
type Store struct {
	mu  sync.Mutex
	now func() time.Time
	rec map[[32]byte]record
}

// New returns an empty store.
func New() *Store {
	return &Store{now: time.Now, rec: map[[32]byte]record{}}
}

// Issue returns a new hex code and stores only its SHA-256.
func (s *Store) Issue(ttl time.Duration) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	code := hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rec[sum] = record{expires: s.now().Add(ttl)}
	return code, nil
}

// Redeem accepts code if it is still unused and unexpired.
func (s *Store) Redeem(code string) error {
	sum := sha256.Sum256([]byte(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.rec[sum]
	if !ok || rec.used || !s.now().Before(rec.expires) {
		return ErrRejected
	}
	rec.used = true
	s.rec[sum] = rec
	return nil
}
