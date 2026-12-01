package jev

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const KeyName = "TYPESAFE_API_KEY"

func LoadKey(envFile string) (string, error) {
	abs, err := filepath.Abs(envFile)
	if err != nil {
		return "", err
	}
	dir, name := filepath.Split(abs)
	if exec.Command("git", "-C", dir, "check-ignore", "-q", "--no-index", "--", name).Run() != nil {
		return "", fmt.Errorf("refusing to read %s: it is not ignored by git", envFile)
	}
	tracked, err := exec.Command("git", "-C", dir, "ls-files", "--", name).Output()
	if err != nil {
		return "", fmt.Errorf("checking whether %s is tracked: %w", envFile, err)
	}
	if strings.TrimSpace(string(tracked)) != "" {
		return "", fmt.Errorf("refusing to read %s: it is tracked by git", envFile)
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", fmt.Errorf("no %s in the environment and %w", KeyName, err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "), "=")
		if !ok || strings.TrimSpace(k) != KeyName {
			continue
		}
		if v = envValue(v); v != "" {
			return v, nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s has no %s", envFile, KeyName)
}

func envValue(v string) string {
	v = strings.TrimSpace(v)
	for _, q := range []string{`"`, `'`} {
		if rest, ok := strings.CutPrefix(v, q); ok {
			if inner, _, closed := strings.Cut(rest, q); closed {
				return inner
			}
			return ""
		}
	}
	v, _, _ = strings.Cut(v, " #")
	return strings.TrimSpace(v)
}

var secretPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"private key block", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
	{"AWS access key ID", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"GitHub token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,})`)},
	{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}`)},
	{"Google OAuth token or secret", regexp.MustCompile(`\bya29\.[0-9A-Za-z_\-]{20,}|GOCSPX-[0-9A-Za-z_\-]{20,}`)},
	{"Slack token", regexp.MustCompile(`\bxox[abprs]-[0-9A-Za-z\-]{10,}`)},
	{"bearer token", regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=\-]{20,}`)},
	{"assigned key, secret, token or password", regexp.MustCompile(`(?i)(api[_-]?key|secret|token|passw(or)?d)["']?\s*[:=]\s*["']?[A-Za-z0-9_./+=\-]{16,}`)},
}

func Scan(text, key string) error {
	for i, line := range strings.Split(text, "\n") {
		if key != "" && strings.Contains(line, key) {
			return fmt.Errorf("refusing to send: line %d of the evidence holds the %s value", i+1, KeyName)
		}
		for _, p := range secretPatterns {
			if p.re.MatchString(line) {
				return fmt.Errorf("refusing to send: line %d of the evidence matches the %s pattern", i+1, p.name)
			}
		}
	}
	return nil
}
