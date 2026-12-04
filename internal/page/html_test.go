package page

import "testing"

func TestToneDarkensAwayFromOne(t *testing.T) {
	for x, want := range map[float64]string{8: "x-b4", 4: "x-b4", 2: "x-b2", 1.5: "x-b2", 1.2: "x-b1", 1.05: "x-0", 1: "x-0", 0.95: "x-0", 0.8: "x-y1", 0.5: "x-y2", 0.3: "x-y4", 0: "x-y4"} {
		if got := tone(&x); got != want {
			t.Errorf("tone(%v) = %s, want %s", x, got, want)
		}
	}
	if got := tone(nil); got != "x-none" {
		t.Errorf("tone(nil) = %s, want x-none", got)
	}
}

func TestFormats(t *testing.T) {
	v := func(f float64) *float64 { return &f }
	for _, c := range [][2]string{
		{fmtMultiple(v(2.26)), "2.3×"},
		{fmtMultiple(v(12.4)), "12×"},
		{fmtMultiple(v(0.04)), "0.04×"},
		{fmtMultiple(v(0.004)), "<0.01×"},
		{fmtMultiple(v(0)), "0.00×"},
		{fmtMultiple(nil), ""},
		{count(1000), "1,000"},
		{count(v(1234567)), "1,234,567"},
		{count((*float64)(nil)), "—"},
		{fmtDay(nil), "—"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}
