package testexec

import (
	"strings"
	"testing"
)

func TestMain(m *testing.M) { Main(m) }

func TestAllowed(t *testing.T) {
	for _, c := range []struct {
		name, refusal string
	}{
		{"git", ""},
		{"vercel", "refusing to run vercel"},
		{"gh", "refusing to run gh"},
		{"chrome", "refusing to run chrome"},
		{"/usr/bin/curl", "refusing to run /usr/bin/curl"},
	} {
		if err := allowed(c.name); (err == nil) != (c.refusal == "") || (err != nil && !strings.Contains(err.Error(), c.refusal)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.refusal)
		}
	}

	t.Run("refuses while HOME is not a temp dir", func(t *testing.T) {
		for _, home := range []string{"", "/Users/made-up", "/home/made-up"} {
			t.Setenv("HOME", home)
			if err := allowed("git"); err == nil || !strings.Contains(err.Error(), "not a temp dir") {
				t.Errorf("HOME=%q: %v", home, err)
			}
		}
	})
}
