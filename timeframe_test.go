package tesseractpro

import "testing"

func TestTimeframe(t *testing.T) {
	valid := map[string]struct {
		count int
		unit  TimeframeUnit
	}{
		"1m": {1, Minutes}, "15m": {15, Minutes}, "4h": {4, Hours}, "1D": {1, Days}, "1W": {1, Weeks},
		"1M": {1, Months}, "30s": {30, Seconds}, "60s": {60, Seconds}, "1440m": {1440, Minutes},
		"24h": {24, Hours}, "365D": {365, Days}, "52W": {52, Weeks}, "12M": {12, Months},
	}
	for s, want := range valid {
		tf, err := ParseTimeframe(s)
		if err != nil {
			t.Errorf("%s: %v", s, err)
			continue
		}
		count, unit, _ := tf.Parts()
		if count != want.count || unit != want.unit {
			t.Errorf("%s: %d %c", s, count, unit)
		}
	}
	for _, s := range []string{"", "m", "0m", "01m", "61s", "1441m", "25h", "366D", "53W", "13M", "1H", "1d", "5", "0.5", "1.5h", "-1m", "+1m", "10000m", "1 m"} {
		if _, err := ParseTimeframe(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
	tf, err := NewTimeframe(4, Hours)
	if err != nil || tf != "4h" {
		t.Errorf("NewTimeframe(4, Hours) = %q, %v", tf, err)
	}
	if _, err := NewTimeframe(0, Minutes); err == nil {
		t.Error("NewTimeframe(0, Minutes) accepted")
	}
}
