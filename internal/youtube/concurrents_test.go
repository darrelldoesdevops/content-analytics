package youtube

import (
	"fmt"
	"strings"
	"testing"
)

func TestConcurrentsMissingStaysMissing(t *testing.T) {
	headers := `"columnHeaders":[{"name":"livestreamPosition"},{"name":"averageConcurrentViewers"},{"name":"peakConcurrentViewers"}]`
	for _, c := range []struct {
		name, body, want, missing string
	}{
		{"one minute", `{` + headers + `,"rows":[[0,31,57]]}`, "average_concurrent_viewers=31 peak_concurrent_viewers=57", ""},
		{"the max peak and the mean of the minutes' averages, not the first minute", `{` + headers + `,"rows":[[0,1,2],[60,4,9],[120,2,5]]}`, "average_concurrent_viewers=2.33 peak_concurrent_viewers=9", ""},
		{"the average rounds to the nearest hundredth, not down", `{` + headers + `,"rows":[[0,0,1],[60,1,1],[120,1,1]]}`, "average_concurrent_viewers=0.67 peak_concurrent_viewers=1", ""},
		{"no rows", `{` + headers + `,"rows":[]}`, "", "Google sent no minutes"},
		{"no rows key", `{` + headers + `}`, "", "Google sent no minutes"},
		{"no average column", `{"columnHeaders":[{"name":"livestreamPosition"},{"name":"peakConcurrentViewers"}],"rows":[[0,57]]}`, "peak_concurrent_viewers=57", "averageConcurrentViewers is not in the report"},
		{"a null average in one minute", `{` + headers + `,"rows":[[0,3,5],[60,null,57]]}`, "peak_concurrent_viewers=57", "averageConcurrentViewers is not a number in every minute"},
		{"a text peak", `{` + headers + `,"rows":[[0,31,"many"]]}`, "average_concurrent_viewers=31", "peakConcurrentViewers is not a number in every minute"},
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
			if strings.Join(missing, "; ") != c.missing {
				t.Fatalf("missing %q, want %q", missing, c.missing)
			}
		})
	}
}
