package seriesgrid

import (
	"testing"
	"time"
)

func TestAlignLeavesGapsAndIgnoresAbsent(t *testing.T) {
	start := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	step := time.Minute
	samples := []Sample{
		{At: start.Add(10 * time.Second), V: 1, OK: true},
		{At: start.Add(70 * time.Second), V: 0, OK: true}, // a real zero must stay zero
		{At: start.Add(130 * time.Second), V: 9, OK: false},
		{At: start.Add(-time.Second), V: 4, OK: true},
		{At: start.Add(5 * time.Minute), V: 4, OK: true}, // exclusive end
	}
	g := Align(samples, start, step, 4)
	if g.V[0] == nil || *g.V[0] != 1 {
		t.Fatalf("bucket 0: got %v", g.V[0])
	}
	if g.V[1] == nil || *g.V[1] != 0 {
		t.Fatalf("bucket 1: a measured zero must not become a gap, got %v", g.V[1])
	}
	if g.V[2] != nil || g.V[3] != nil {
		t.Fatalf("missing buckets must stay nil, got %#v", g.V)
	}
}

func TestAlignKeepsLatestInBucket(t *testing.T) {
	start := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	g := Align([]Sample{
		{At: start.Add(10 * time.Second), V: 1, OK: true},
		{At: start.Add(20 * time.Second), V: 2, OK: true},
	}, start, time.Minute, 1)
	if g.V[0] == nil || *g.V[0] != 2 {
		t.Fatalf("got %v", g.V[0])
	}
}

func TestAlignRejectsBadShape(t *testing.T) {
	g := Align(nil, time.Now(), 0, 10)
	if len(g.V) != 0 {
		t.Fatalf("expected empty, got %d", len(g.V))
	}
}
