package checkout

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The .env names the checkout collector reads.
const (
	TokenName   = "VERCEL_TOKEN"
	TeamName    = "VERCEL_TEAM_ID"
	ProjectName = "VERCEL_PROJECT_ID"
)

// EnvFile is the ignored file in the repo root that holds the Vercel access
// token, team and project. ca pass runs from the repo root.
const EnvFile = ".env"

// Credentials reach the checkout's Vercel project. Token is secret: it is sent
// only in the Authorization header, never logged or archived.
type Credentials struct {
	Token, Team, Project string
}

// FromEnv takes the credentials from .env names and values, and names every
// one that is missing or empty, never a value.
func FromEnv(env map[string]string) (Credentials, error) {
	c := Credentials{Token: env[TokenName], Team: env[TeamName], Project: env[ProjectName]}
	var missing []string
	for _, n := range [][2]string{{TokenName, c.Token}, {TeamName, c.Team}, {ProjectName, c.Project}} {
		if n[1] == "" {
			missing = append(missing, n[0])
		}
	}
	if len(missing) > 0 {
		return Credentials{}, fmt.Errorf("no %s in %s", strings.Join(missing, ", "), EnvFile)
	}
	return c, nil
}

// LoadEnv reads the credentials from envFile, refusing a file git would track.
func LoadEnv(envFile string) (Credentials, error) {
	abs, err := filepath.Abs(envFile)
	if err != nil {
		return Credentials{}, err
	}
	if _, err := os.Stat(abs); err != nil {
		return Credentials{}, fmt.Errorf("no %s file; copy .env.example to %s and fill in %s, %s and %s", envFile, envFile, TokenName, TeamName, ProjectName)
	}
	dir, name := filepath.Split(abs)
	if exec.Command("git", "-C", dir, "check-ignore", "-q", "--no-index", "--", name).Run() != nil {
		return Credentials{}, fmt.Errorf("refusing to read %s: it is not ignored by git", envFile)
	}
	tracked, err := exec.Command("git", "-C", dir, "ls-files", "--", name).Output()
	if err != nil {
		return Credentials{}, fmt.Errorf("checking whether %s is tracked: %w", envFile, err)
	}
	if strings.TrimSpace(string(tracked)) != "" {
		return Credentials{}, fmt.Errorf("refusing to read %s: it is tracked by git", envFile)
	}
	f, err := os.Open(abs)
	if err != nil {
		return Credentials{}, fmt.Errorf("reading %s: %w", envFile, err)
	}
	defer func() { _ = f.Close() }()
	env := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "), "=")
		if k = strings.TrimSpace(k); ok && (k == TokenName || k == TeamName || k == ProjectName) {
			env[k] = envValue(v)
		}
	}
	if err := sc.Err(); err != nil {
		return Credentials{}, err
	}
	return FromEnv(env)
}

func envValue(v string) string {
	v = strings.TrimSpace(v)
	for _, q := range []string{`"`, `'`} {
		if rest, ok := strings.CutPrefix(v, q); ok {
			inner, _, _ := strings.Cut(rest, q)
			return inner
		}
	}
	v, _, _ = strings.Cut(v, " #")
	return strings.TrimSpace(v)
}
