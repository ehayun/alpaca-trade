package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Level of the circuit breaker. Each level allows less than the one before it.
type Level int

const (
	Green  Level = iota // normal
	Yellow              // new entries at half size
	Orange              // no new entries; open positions keep their stops
	Red                 // close all positions, write the lock file, stop until Eli releases it
)

func (l Level) String() string { return [...]string{"GREEN", "YELLOW", "ORANGE", "RED"}[l] }

// MarshalText writes the name of the level in the state files and in the API.
func (l Level) MarshalText() ([]byte, error) { return []byte(l.String()), nil }

// UnmarshalText reads a level that MarshalText wrote.
func (l *Level) UnmarshalText(b []byte) error {
	for x := Green; x <= Red; x++ {
		if x.String() == string(b) {
			*l = x
			return nil
		}
	}
	return fmt.Errorf("unknown breaker level %q", b)
}

// Health is what the kernel knows at one reconciliation.
type Health struct {
	DayPct    float64       // change of the equity today, in percent (a loss is negative)
	WeekPct   float64       // change since the start of the week
	HighVol   bool          // the radar says VOL_EXPANSION or MACRO_EVENT_RISK
	SlipBps   float64       // average slippage of the last fills
	FeedAge   time.Duration // age of the newest quote, in trading hours only; 0 outside them
	DesyncRun int           // reconciliations in a row where the account and the book do not agree
	Panic     bool          // a loop of the engine failed
}

// Breaker is the state of the circuit breaker.
type Breaker struct {
	Level  Level     `json:"level"`
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
	Day    string    `json:"day"` // the trading day of the level; YELLOW and ORANGE end with it
}

// next is the state machine. A level only goes up during a day. A new day brings YELLOW and ORANGE back to
// GREEN, and then the checks of that day decide. RED stays until Eli releases it (the lock file).
func next(b Breaker, h Health, p Params, day string, now time.Time) Breaker {
	if b.Level == Red {
		return b
	}
	if b.Day != day {
		b = Breaker{Level: Green, Day: day, Since: now}
	}
	level, reason := Green, ""
	switch {
	case h.Panic:
		level, reason = Red, "תקלה בלולאה של המנוע"
	case h.WeekPct <= -p.RedWeekPct:
		level, reason = Red, fmt.Sprintf("הפסד שבועי %.1f%%", h.WeekPct)
	case h.FeedAge > p.StaleFeed:
		level, reason = Red, fmt.Sprintf("אין מחירים חדשים %s", h.FeedAge.Round(time.Second))
	case p.DesyncChecks > 0 && h.DesyncRun >= p.DesyncChecks:
		level, reason = Red, "החשבון והמנוע לא מסונכרנים"
	case h.DayPct <= -p.OrangeDayPct:
		level, reason = Orange, fmt.Sprintf("הפסד יומי %.1f%%", h.DayPct)
	case h.SlipBps > p.SlipBps:
		level, reason = Orange, fmt.Sprintf("החלקה ממוצעת %.0f נקודות בסיס", h.SlipBps)
	case h.DayPct <= -p.YellowDayPct:
		level, reason = Yellow, fmt.Sprintf("הפסד יומי %.1f%%", h.DayPct)
	case h.HighVol:
		level, reason = Yellow, "תנודתיות גבוהה"
	}
	if level > b.Level {
		b.Level, b.Reason, b.Since = level, reason, now
	}
	return b
}

// sizeFactor is how much of the planned size a new entry gets at this level.
func (l Level) sizeFactor() float64 { return [...]float64{1, 0.5, 0, 0}[l] }

// lockPath is the file that RED writes. While it is there the kernel does nothing but close positions.
func lockPath(p Params) string { return filepath.Join(p.Dir, "LOCK") }

func writeLock(p Params, b Breaker) error {
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(lockPath(p), []byte(b.Since.Format(time.RFC3339)+" "+b.Reason+"\n"), 0o644)
}

func locked(p Params) bool {
	_, err := os.Stat(lockPath(p))
	return err == nil
}

// release removes the lock and brings the breaker back to GREEN.
func release(p Params) error {
	if err := os.Remove(lockPath(p)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
