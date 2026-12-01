package tiktok

import (
	"bufio"
	"os"
	"strings"
)

// HandleFrom is the TikTok handle named TIKTOK_HANDLE in the environment or,
// failing that, in envFile; "" when neither names it. It is not a secret.
func HandleFrom(envFile string) string {
	if h := strings.TrimSpace(os.Getenv(HandleName)); h != "" {
		return h
	}
	f, err := os.Open(envFile)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "), "=")
		if ok && strings.TrimSpace(k) == HandleName {
			v, _, _ = strings.Cut(v, "#")
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}
