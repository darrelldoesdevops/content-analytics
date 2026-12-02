package lint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const refusalTest = "TestRefusesUndocumented"

type testEvent struct {
	Action, Package, Test string
}

func unrefused(events []testEvent, pkgs []string) []string {
	var out []string
	for _, p := range pkgs {
		if !slices.ContainsFunc(events, func(e testEvent) bool {
			name, ok := strings.CutPrefix(e.Test, refusalTest+"/")
			return ok && e.Action == "pass" && e.Package == module+p && strings.HasPrefix(name, "an_undocumented_")
		}) {
			out = append(out, fmt.Sprintf(`%s has no passing %s case named "an undocumented ..." that sends a parameter or metric its platform does not document and expects the refusal; add one like internal/fake/instagramapi/instagramapi_test.go`, p, refusalTest))
		}
	}
	return out
}

func TestFakesRefuseUndocumented(t *testing.T) {
	args := []string{"test", "-json", "-run", "^" + refusalTest + "$"}
	for _, p := range fakes {
		args = append(args, "./"+p)
	}
	cmd := testexec.Command(t, "go", args...)
	cmd.Dir = filepath.Join("..", "..")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	var events []testEvent
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var e testEvent
		if err := dec.Decode(&e); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
		}
		e.Package = strings.TrimSpace(e.Package)
		events = append(events, e)
	}
	if runErr != nil && len(events) == 0 {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), runErr, stderr.String())
	}
	for _, msg := range unrefused(events, fakes) {
		t.Error(msg)
	}

	pass := func(pkg, name string) testEvent {
		return testEvent{"pass", module + pkg, refusalTest + "/" + name}
	}
	for _, c := range []struct {
		name   string
		events []testEvent
		want   int
	}{
		{"a fake refusing an undocumented metric", []testEvent{pass("internal/fake", "an_undocumented_metric")}, 0},
		{"a fake with only documented cases", []testEvent{pass("internal/fake", "a_documented_request")}, 1},
		{"a fake whose undocumented case fails", []testEvent{{"fail", module + "internal/fake", refusalTest + "/an_undocumented_parameter"}}, 1},
		{"the case in another test", []testEvent{{"pass", module + "internal/fake", "TestOther/an_undocumented_parameter"}}, 1},
		{"the case in another fake", []testEvent{pass("internal/fakeyoutube", "an_undocumented_metric")}, 1},
		{"a fake with no test at all", nil, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := unrefused(c.events, []string{"internal/fake"}); len(got) != c.want {
				t.Errorf("got %q, want %d messages", got, c.want)
			}
		})
	}
}
