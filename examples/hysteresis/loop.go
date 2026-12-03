// Package hysteresis is a small state machine for a fictional lab alarm.
//
// A reading at or above the open threshold raises an alarm. The alarm ends
// only after several consecutive readings below a lower clear threshold.
// Readings in between reset that streak. Missing readings do not count as
// recovery and do not raise a new alarm. After the alarm ends, a non-critical
// reading is ignored until the cooldown passes.
//
// Numbers and names here are example parameters, not a copy of any product.
package hysteresis

import "time"

const (
	LevelNone = iota
	LevelHold
	LevelWarn
	LevelCrit
)

// Policy is the example configuration: three clear readings and a short cooldown.
type Policy struct {
	Warn          float64
	Crit          float64
	Clear         float64
	RecoveryNeed  int
	Cooldown      time.Duration
}

func ExamplePolicy() Policy {
	return Policy{Warn: 70, Crit: 90, Clear: 50, RecoveryNeed: 3, Cooldown: 10 * time.Minute}
}

// Reading is one evaluation. Known is false when the sensor did not answer.
type Reading struct {
	At    time.Time
	Value float64
	Known bool
}

// Alarm is the durable part of the state.
type Alarm struct {
	Open        bool
	Critical    bool
	Streak      int
	ResolvedAt  time.Time
	HadResolved bool
}

func level(p Policy, v float64) int {
	switch {
	case v >= p.Crit:
		return LevelCrit
	case v >= p.Warn:
		return LevelWarn
	case v < p.Clear:
		return LevelNone
	default:
		return LevelHold
	}
}

// Step folds one reading into the alarm. The boolean reports whether this
// reading changed the open/critical flags or resolved the alarm.
func Step(p Policy, a Alarm, r Reading) (Alarm, bool) {
	if p.RecoveryNeed < 1 {
		p.RecoveryNeed = 1
	}
	if !r.Known {
		return a, false
	}
	lv := level(p, r.Value)
	beforeOpen, beforeCrit := a.Open, a.Critical

	switch {
	case lv >= LevelWarn:
		if !a.Open {
			if a.HadResolved && r.At.Sub(a.ResolvedAt) < p.Cooldown && lv < LevelCrit {
				return a, false
			}
			a.Open = true
			a.Streak = 0
		}
		if lv == LevelCrit {
			a.Critical = true
		}
	case lv == LevelHold:
		if a.Open {
			a.Streak = 0
		}
	default:
		if a.Open {
			a.Streak++
			if a.Streak >= p.RecoveryNeed {
				a.Open = false
				a.Critical = false
				a.Streak = 0
				a.ResolvedAt = r.At
				a.HadResolved = true
			}
		}
	}
	changed := a.Open != beforeOpen || a.Critical != beforeCrit
	return a, changed
}
