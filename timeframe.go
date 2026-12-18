package tesseractpro

import (
	"fmt"
	"strconv"
)

// Timeframe is a bar length in the public form: a count of 1 to 9999 and a
// case-sensitive unit, such as "1m", "15m", "4h", "1D", "1W" or "1M". Days,
// weeks and months are trading periods of the market's session calendar.
type Timeframe string

// TimeframeUnit is the unit of a Timeframe.
type TimeframeUnit byte

// Timeframe units and the largest count each allows.
const (
	Seconds TimeframeUnit = 's' // up to 60
	Minutes TimeframeUnit = 'm' // up to 1440
	Hours   TimeframeUnit = 'h' // up to 24
	Days    TimeframeUnit = 'D' // up to 365
	Weeks   TimeframeUnit = 'W' // up to 52
	Months  TimeframeUnit = 'M' // up to 12
)

// maxCount is the largest count each unit allows.
func (u TimeframeUnit) maxCount() int {
	switch u {
	case Seconds:
		return 60
	case Minutes:
		return 1440
	case Hours:
		return 24
	case Days:
		return 365
	case Weeks:
		return 52
	case Months:
		return 12
	}
	return 0
}

// NewTimeframe builds a timeframe from a count and a unit, such as
// NewTimeframe(4, Hours) for "4h".
func NewTimeframe(count int, unit TimeframeUnit) (Timeframe, error) {
	tf := Timeframe(strconv.Itoa(count) + string(rune(unit)))
	if err := tf.Validate(); err != nil {
		return "", err
	}
	return tf, nil
}

// ParseTimeframe validates s and returns it as a Timeframe.
func ParseTimeframe(s string) (Timeframe, error) {
	tf := Timeframe(s)
	if err := tf.Validate(); err != nil {
		return "", err
	}
	return tf, nil
}

// Validate reports whether t is a valid public timeframe.
func (t Timeframe) Validate() error {
	_, _, err := t.Parts()
	return err
}

// Parts returns the count and the unit of t.
func (t Timeframe) Parts() (int, TimeframeUnit, error) {
	s := string(t)
	if len(s) < 2 || len(s) > 5 || s[0] < '1' || s[0] > '9' {
		return 0, 0, fmt.Errorf("tesseractpro: invalid timeframe %q: want a count of 1-9999 and a unit (s m h D W M)", s)
	}
	unit := TimeframeUnit(s[len(s)-1])
	limit := unit.maxCount()
	if limit == 0 {
		return 0, 0, fmt.Errorf("tesseractpro: invalid timeframe %q: unknown unit %q (want s m h D W M)", s, string(rune(unit)))
	}
	count, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || count < 1 {
		return 0, 0, fmt.Errorf("tesseractpro: invalid timeframe %q: want a count of 1-9999 and a unit (s m h D W M)", s)
	}
	if count > limit {
		return 0, 0, fmt.Errorf("tesseractpro: invalid timeframe %q: at most %d%c", s, limit, unit)
	}
	return count, unit, nil
}

// String returns t as written.
func (t Timeframe) String() string { return string(t) }
