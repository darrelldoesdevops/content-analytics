package raw

import (
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestNumberKeepsWhetherCaReadTypedIt(t *testing.T) {
	at := time.Date(2026, 1, 7, 9, 0, 0, 0, content.Pacific)
	for _, tc := range []struct {
		path  string
		typed bool
	}{
		{"raw/manual/2026-01-07/x.json", true},
		{"raw/sheet/2026-01-07/t01-090000.csv", false},
		{"raw/youtube/2026-01-07/x.json", false},
	} {
		r := Read{Path: tc.path, Post: "t01-A1-tiktok", ReadAt: at, AsOf: at.Add(time.Hour), Kind: content.Poll, Source: content.Manual}
		n := r.Number("views", 12)
		want := content.Number{Post: r.Post, Metric: "views", Value: 12, Kind: content.Poll, Source: content.Manual, ReadAt: at, AsOf: at.Add(time.Hour), RawPath: tc.path, Typed: tc.typed}
		if n != want {
			t.Errorf("%s: Number = %+v, want %+v", tc.path, n, want)
		}
	}
}
