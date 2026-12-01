package tiktok_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/tiktok"
)

func TestHandleFrom(t *testing.T) {
	env := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(env, []byte("VERCEL_TOKEN=made-up\nexport TIKTOK_HANDLE=\"made.up.creator\" # the handle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(tiktok.HandleName, "")
	if got := tiktok.HandleFrom(env); got != "made.up.creator" {
		t.Fatalf("HandleFrom = %q", got)
	}
	if got := tiktok.HandleFrom(filepath.Join(t.TempDir(), ".env")); got != "" {
		t.Fatalf("HandleFrom with no file = %q", got)
	}
	t.Setenv(tiktok.HandleName, "other.made.up")
	if got := tiktok.HandleFrom(env); got != "other.made.up" {
		t.Fatalf("the environment did not win: %q", got)
	}
}
