package youtube

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestConcurrentsJoinOnlyTheirOwnVideo(t *testing.T) {
	at := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
	asOf := time.Date(2026, 1, 15, 0, 0, 0, 0, content.Pacific)
	var views content.Numbers
	views.Set("views", 700)
	other := raw.Read{URL: WatchURL("Othr0000009"), AsOf: asOf, Kind: content.Daily, Source: content.API, Numbers: views}
	live := history{Video: "Live0000003", PublishedAt: "2026-01-08T03:00:00Z", Report: json.RawMessage(
		`{"columnHeaders":[{"name":"livestreamPosition"},{"name":"averageConcurrentViewers"},{"name":"peakConcurrentViewers"}],"rows":[[0,31,57]]}`)}

	reads, err := addConcurrents([]raw.Read{other}, live, at, "raw/youtube/x.json", "2026-01-17")
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 || reads[0].Numbers.Len() != 1 {
		t.Fatalf("reads %+v: the concurrents went onto another video's read", reads)
	}
	if v, ok := reads[1].Numbers.Get("peak_concurrent_viewers"); reads[1].URL != WatchURL("Live0000003") || !ok || v != 57 {
		t.Fatalf("live read %+v", reads[1])
	}

	if reads, err := addConcurrents(nil, live, at, "raw/youtube/x.json", "2026-01-14"); err != nil || len(reads) != 1 {
		t.Fatalf("reads %+v (%v): the 7d day, Jan 14, has arrived", reads, err)
	}
	if reads, err := addConcurrents(nil, live, at, "raw/youtube/x.json", "2026-01-13"); err != nil || len(reads) != 0 {
		t.Fatalf("reads %+v (%v): the 7d day has not arrived, so the concurrents must wait", reads, err)
	}
}
