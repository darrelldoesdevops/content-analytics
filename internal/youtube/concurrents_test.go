package youtube

import (
	"fmt"
	"strings"
	"testing"
)

func TestConcurrentsMissingStaysMissing(t *testing.T) {
	headers := `"columnHeaders":[{"name":"averageConcurrentViewers"},{"name":"peakConcurrentViewers"}]`
	for _, c := range []struct {
		name, body, want, missing string
	}{
		{"one row", `{` + headers + `,"rows":[[31,57]]}`, "average_concurrent_viewers=31 peak_concurrent_viewers=57", ""},
		{"no rows", `{` + headers + `,"rows":[]}`, "", ""},
		{"no rows key", `{` + headers + `}`, "", ""},
		{"one column", `{"columnHeaders":[{"name":"peakConcurrentViewers"}],"rows":[[57]]}`, "peak_concurrent_viewers=57", ""},
		{"a null average", `{` + headers + `,"rows":[[null,57]]}`, "peak_concurrent_viewers=57", "averageConcurrentViewers"},
		{"a text peak", `{` + headers + `,"rows":[[31,"many"]]}`, "average_concurrent_viewers=31", "peakConcurrentViewers"},
	} {
		t.Run(c.name, func(t *testing.T) {
			n, missing, err := concurrents([]byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for m, v := range n.All() {
				got = append(got, fmt.Sprintf("%s=%v", m, v))
			}
			if strings.Join(got, " ") != c.want {
				t.Fatalf("numbers %v, want %q: a missing number must have no value, never 0", got, c.want)
			}
			if strings.Join(missing, " ") != c.missing {
				t.Fatalf("missing %v, want %q", missing, c.missing)
			}
		})
	}
	if _, _, err := concurrents([]byte(`{` + headers + `,"rows":[[1,2],[3,4]]}`)); err == nil {
		t.Fatal("two rows for one stream were taken")
	}
}
