package content

import (
	"testing"
	"time"
)

func TestSpanFrom(t *testing.T) {
	for _, tc := range []struct {
		checkIn    CheckIn
		due, limit float64
	}{
		{CheckIns[0], 24, 48},
		{CheckIns[1], 7 * 24, 9 * 24},
		{CheckIns[2], 28 * 24, 35 * 24},
	} {
		s := tc.checkIn.SpanFrom(published)
		if !s.Due.Equal(at(tc.due)) || !s.Limit.Equal(at(tc.limit)) {
			t.Errorf("%s: SpanFrom = %v to %v, want %v to %v", tc.checkIn.Name, s.Due, s.Limit, at(tc.due), at(tc.limit))
		}
		if d := tc.checkIn.SpanDue(at(tc.due)); d != s {
			t.Errorf("%s: SpanDue = %v, want %v", tc.checkIn.Name, d, s)
		}
	}
}

func TestSpanBoundsAreInclusive(t *testing.T) {
	s := CheckIns[1].SpanFrom(published)
	for _, tc := range []struct {
		hours  float64
		counts bool
		timing Timing
	}{
		{7*24 - 1.0/60, false, Upcoming},
		{7 * 24, true, DueNow},
		{8 * 24, true, DueNow},
		{9 * 24, true, DueNow},
		{9*24 + 1.0/3600, false, PastLimit},
	} {
		now := at(tc.hours)
		if got := s.Counts(now); got != tc.counts {
			t.Errorf("Counts at %vh = %v, want %v", tc.hours, got, tc.counts)
		}
		if got := s.At(now); got != tc.timing {
			t.Errorf("At %vh = %q, want %q", tc.hours, got, tc.timing)
		}
	}
}

func TestSpanAtNanosecondEdges(t *testing.T) {
	s := CheckIns[0].SpanFrom(published)
	if s.Counts(s.Due.Add(-time.Nanosecond)) || !s.Counts(s.Due) || !s.Counts(s.Limit) || s.Counts(s.Limit.Add(time.Nanosecond)) {
		t.Errorf("24h span %v to %v does not include exactly its two ends", s.Due, s.Limit)
	}
}

func TestCheckInHours(t *testing.T) {
	if age, limit := CheckIns[2].Hours(); age != 672 || limit != 840 {
		t.Errorf("28d Hours = %v, %v, want 672, 840", age, limit)
	}
	if got := CountedSince(at(35 * 24)); !got.Equal(published) {
		t.Errorf("CountedSince = %v, want %v", got, published)
	}
}
