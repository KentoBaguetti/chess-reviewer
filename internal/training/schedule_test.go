package training

import (
	"testing"
	"time"
)

func TestAdvance(t *testing.T) {
	zone, err := time.LoadLocation("America/Vancouver")
	if err != nil {
		t.Fatal(err)
	}
	// The local evening before the clocks move forward. Adding 24 elapsed
	// hours here could land on a different date from one calendar day.
	now := time.Date(2026, 3, 7, 23, 30, 0, 0, zone)
	if date := Date(now.UTC(), zone); date != "2026-03-07" {
		t.Fatalf("local date = %s", date)
	}
	step := 0
	for _, want := range []string{"2026-03-08", "2026-03-10", "2026-03-14", "2026-03-21", "2026-03-21"} {
		var due string
		step, due = Advance(now.UTC(), zone, step, true)
		if due != want {
			t.Fatalf("due after solve = %s, want %s", due, want)
		}
	}
	if step, due := Advance(now.UTC(), zone, step, false); step != 0 || due != "2026-03-08" {
		t.Fatalf("miss resets the step and date, got %d and %s", step, due)
	}
}
