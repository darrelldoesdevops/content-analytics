package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestObservationsRefuseAnAsOfThatIsNoTime(t *testing.T) {
	data := dataWithSheet(t)
	db := rebuilt(t, data)
	rw, err := openRW(filepath.Join(data, "store.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rw.Close() }()
	if _, err := rw.Exec(`UPDATE observations SET as_of = 'not a time' WHERE post_id = 't01-A1-tiktok' AND status = 'read'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Observations(db, "t01-A1-tiktok"); err == nil {
		t.Fatal("want an error for an as_of that is no time")
	}
	if _, err := Multiples(db, "t01-A1-tiktok"); err == nil {
		t.Fatal("Multiples: want the same error")
	}
}

func TestLateReadIsStoredWithItsHoursPastLimit(t *testing.T) {
	data := dataWithSheet(t)
	var nums content.Numbers
	nums.Set("views", 2000)
	readAt := time.Date(2026, 1, 8, 5, 0, 0, 0, content.Pacific)
	enter(t, data, raw.Entry{Piece: "t01-A1", Platform: content.YouTube, ReadAt: readAt, Source: content.Manual, Numbers: nums}, readAt)
	db := rebuilt(t, data)

	obs, err := Observations(db, "t01-A1-youtube")
	if err != nil {
		t.Fatal(err)
	}
	var views *ObservationRow
	for i, o := range obs {
		if o.CheckIn == "24h" && o.Metric == "views" {
			views = &obs[i]
		}
		if o.CheckIn != "24h" && o.PastLimitHours != nil {
			t.Errorf("%s %s carries a late mark: %+v", o.CheckIn, o.Metric, o)
		}
	}
	if views == nil || views.Status != string(content.Read) || *views.Value != 2000 || views.PastLimitHours == nil || *views.PastLimitHours != 12 {
		t.Fatalf("24h views = %+v, want the 60h typed read, 12h past limit", views)
	}

	multiples, err := Multiples(db, "t01-A1-youtube")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range multiples {
		if m.CheckIn == "24h" && m.Metric == "views" {
			found = true
			if m.Value != 2000 || m.PastLimitHours == nil || *m.PastLimitHours != 12 {
				t.Errorf("24h views multiple = %+v, want 2000 marked 12h past limit", m)
			}
		}
	}
	if !found {
		t.Fatal("no 24h views multiple for the late read")
	}

	inTime, err := Observations(db, "t01-A1-tiktok")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, o := range inTime {
		if o.Status == string(content.Read) {
			read++
			if o.PastLimitHours != nil {
				t.Errorf("%s %s read inside the Span carries a late mark: %+v", o.CheckIn, o.Metric, o)
			}
		}
	}
	if read == 0 {
		t.Fatal("no reads inside the Span to check")
	}
	if got := pastLimit("7d", nil, &readAt); got != nil {
		t.Errorf("pastLimit with no due time = %v, want nil", *got)
	}
	due := readAt
	if got := pastLimit("1h", &due, &readAt); got != nil {
		t.Errorf("pastLimit for an unknown Check-in = %v, want nil", *got)
	}
}
