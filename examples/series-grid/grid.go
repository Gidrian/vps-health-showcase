// Package seriesgrid aligns timestamped samples onto a fixed grid.
//
// It is an illustration of a chart contract: a missing sample stays missing.
// Gaps are not interpolated and they are not written as zero.
// This package is not part of any monitoring agent.
package seriesgrid

import "time"

// Sample is one observation. V is meaningful only when OK is true.
type Sample struct {
	At time.Time
	V  float64
	OK bool
}

// Grid is a row of nullable values. Index i corresponds to Start + i*Step.
type Grid struct {
	Start time.Time
	Step  time.Duration
	V     []*float64
}

// Align places samples into n buckets of size step, beginning at start.
// A bucket with no sample is nil. Two samples in one bucket keep the latest.
// Samples outside the grid are ignored. A non-positive step or count yields
// an empty grid.
func Align(samples []Sample, start time.Time, step time.Duration, n int) Grid {
	g := Grid{Start: start, Step: step}
	if step <= 0 || n <= 0 {
		return g
	}
	g.V = make([]*float64, n)
	end := start.Add(time.Duration(n) * step)
	for _, s := range samples {
		if !s.OK || s.At.Before(start) || !s.At.Before(end) {
			continue
		}
		i := int(s.At.Sub(start) / step)
		if i < 0 || i >= n {
			continue
		}
		v := s.V
		g.V[i] = &v
	}
	return g
}
