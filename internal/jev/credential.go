package jev

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/darrelldoesdevops/content-analytics/internal/secretfile"
)

const KeyName = "TYPESAFE_API_KEY"

func LoadKey(envFile string) (string, error) {
	f, err := secretfile.Open(envFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: no %s in the environment and %w", ErrUnavailable, KeyName, err)
	}
	if err != nil {
		return "", err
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
	return "", fmt.Errorf("%w: %s has no %s", ErrUnavailable, envFile, KeyName)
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

// SecretError is a secret-pattern hit. It names where and which pattern,
// never the matched text.
type SecretError struct {
	Where, Pattern string
}

func (e *SecretError) Error() string {
	return fmt.Sprintf("possible secret in the diff: %s (%s)", e.Where, e.Pattern)
}

// ScanRequest scans everything a request would send. A hit in the diff is
// located by file and line in that file.
func ScanRequest(req *Request, key string) error {
	file, line := "", 0
	for i, text := range strings.Split(req.State.Diff, "\n") {
		switch {
		case strings.HasPrefix(text, "diff --git "):
			file, line = "", 0
			if j := strings.LastIndex(text, " b/"); j >= 0 {
				file = text[j+3:]
			}
		case strings.HasPrefix(text, "@@"):
			line = hunkStart(text) - 1
		case strings.HasPrefix(text, "+"), strings.HasPrefix(text, " "):
			line++
		}
		if name := match(text, key); name != "" {
			where := fmt.Sprintf("line %d of the diff summary", i+1)
			if file != "" {
				where = fmt.Sprintf("%s:%d", file, max(line, 1))
			}
			return &SecretError{Where: where, Pattern: name}
		}
	}
	for _, text := range strings.Split(req.State.Purpose, "\n") {
		if name := match(text, key); name != "" {
			return &SecretError{Where: "the pull request's stated purpose", Pattern: name}
		}
	}
	parts := []string{req.State.Instruction, req.State.Glossary}
	for _, q := range req.Questions {
		parts = append(parts, q.Instructions)
		for _, v := range q.Criteria {
			parts = append(parts, v)
		}
	}
	for _, text := range strings.Split(strings.Join(parts, "\n"), "\n") {
		if name := match(text, key); name != "" {
			return &SecretError{Where: "the glossary or the question bank", Pattern: name}
		}
	}
	return nil
}

func hunkStart(header string) int {
	_, after, _ := strings.Cut(header, " +")
	n := 0
	for _, r := range after {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func match(line, key string) string {
	if key != "" && strings.Contains(line, key) {
		return "the " + KeyName + " value"
	}
	for _, p := range secretPatterns {
		if p.re.MatchString(line) {
			return p.name
		}
	}
	return ""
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
