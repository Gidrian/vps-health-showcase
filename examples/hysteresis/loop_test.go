package hysteresis

import (
	"testing"
	"time"
)

func at(min int) time.Time {
	return time.Date(2026, 11, 6, 12, min, 0, 0, time.UTC)
}

func known(min int, v float64) Reading { return Reading{At: at(min), Value: v, Known: true} }

func TestOpensWarnAndEscalatesWithoutDowngrade(t *testing.T) {
	p := ExamplePolicy()
	var a Alarm
	a, _ = Step(p, a, known(0, 75))
	if !a.Open || a.Critical {
		t.Fatalf("warning should open without being critical: %+v", a)
	}
	a, _ = Step(p, a, known(1, 95))
	if !a.Critical {
		t.Fatalf("expected escalation")
	}
	a, _ = Step(p, a, known(2, 75))
	if !a.Critical {
		t.Fatalf("an open critical alarm must not fall back to warning: %+v", a)
	}
}

func TestHoldResetsStreakAndMissingDoesNotResolve(t *testing.T) {
	p := ExamplePolicy()
	a := Alarm{Open: true}
	a, _ = Step(p, a, known(0, 40))
	a, _ = Step(p, a, known(1, 40))
	if a.Streak != 2 || !a.Open {
		t.Fatalf("streak: %+v", a)
	}
	a, _ = Step(p, a, known(2, 60)) // between clear and warn
	if a.Streak != 0 || !a.Open {
		t.Fatalf("hold should reset the streak: %+v", a)
	}
	before := a
	a, changed := Step(p, a, Reading{At: at(3), Known: false})
	if changed || a != before {
		t.Fatalf("missing data changed state: %+v changed=%v", a, changed)
	}
}

func TestRecoveryThenCooldown(t *testing.T) {
	p := ExamplePolicy()
	a := Alarm{Open: true, Critical: true}
	for i := 0; i < 3; i++ {
		a, _ = Step(p, a, known(i, 10))
	}
	if a.Open || !a.HadResolved {
		t.Fatalf("expected resolution: %+v", a)
	}
	a, changed := Step(p, a, known(4, 75))
	if changed || a.Open {
		t.Fatalf("warning during cooldown should be ignored: %+v", a)
	}
	a, _ = Step(p, a, known(5, 95))
	if !a.Open || !a.Critical {
		t.Fatalf("critical during cooldown should reopen: %+v", a)
	}
}
