package singleuse

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s := New()
	base := time.Date(2026, 11, 6, 15, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return base }
	return s
}

func TestRedeemOnceAndRejectUnknown(t *testing.T) {
	s := newStore(t)
	code, err := s.Issue(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Redeem(code); err != nil {
		t.Fatal(err)
	}
	if err := s.Redeem(code); err != ErrRejected {
		t.Fatalf("second redeem: %v", err)
	}
	if err := s.Redeem("not-a-code"); err != ErrRejected {
		t.Fatalf("unknown: %v", err)
	}
}

func TestExpiredCode(t *testing.T) {
	s := newStore(t)
	code, err := s.Issue(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Date(2026, 11, 6, 15, 2, 0, 0, time.UTC) }
	if err := s.Redeem(code); err != ErrRejected {
		t.Fatalf("expired: %v", err)
	}
}

func TestConcurrentRedeemHasOneWinner(t *testing.T) {
	s := newStore(t)
	code, err := s.Issue(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	const n = 32
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			<-start
			if s.Redeem(code) == nil {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("wins = %d, want 1", wins.Load())
	}
}
