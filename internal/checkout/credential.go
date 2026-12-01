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
	TeamName    = "VERCEL_TEAM_ID"
	ProjectName = "VERCEL_PROJECT_ID"
	CLIName     = "VERCEL_CLI"
	ScopeName   = "VERCEL_SCOPE"
)

// EnvFile is the ignored file in the repo root that names the Vercel team and
// project, and optionally the Vercel CLI and the team's slug. ca pass runs
// from the repo root.
const EnvFile = ".env"

// Env is what .env tells the checkout collector: the team and project whose
// Web Analytics it reads, the Vercel CLI to run when it is not in the usual
// places, and the --scope to give the CLI when it is not the team ID. None of
// it is secret: the CLI keeps its own login.
type Env struct {
	Team, Project, CLI, Scope string
}

// CLIScope is the --scope every Vercel CLI request names, so no request
// depends on the CLI's current team: Scope if set, else Team.
func (e Env) CLIScope() string {
	if e.Scope != "" {
		return e.Scope
	}
	return e.Team
}

// FromEnv takes the team, project, CLI and scope from .env names and values, and
// names every required one that is missing or empty, never a value.
func FromEnv(env map[string]string) (Env, error) {
	e := Env{Team: env[TeamName], Project: env[ProjectName], CLI: env[CLIName], Scope: env[ScopeName]}
	var missing []string
	for _, n := range [][2]string{{TeamName, e.Team}, {ProjectName, e.Project}} {
		if n[1] == "" {
			missing = append(missing, n[0])
		}
	}
	if len(missing) > 0 {
		return Env{}, fmt.Errorf("no %s in %s", strings.Join(missing, ", "), EnvFile)
	}
	return e, nil
}

// LoadEnv reads the team, project, CLI and scope from envFile, refusing a file git
// would track.
func LoadEnv(envFile string) (Env, error) {
	abs, err := filepath.Abs(envFile)
	if err != nil {
		return Env{}, err
	}
	if _, err := os.Stat(abs); err != nil {
		return Env{}, fmt.Errorf("no %s file; copy .env.example to %s and fill in %s and %s", envFile, envFile, TeamName, ProjectName)
	}
	dir, name := filepath.Split(abs)
	if exec.Command("git", "-C", dir, "check-ignore", "-q", "--no-index", "--", name).Run() != nil {
		return Env{}, fmt.Errorf("refusing to read %s: it is not ignored by git", envFile)
	}
	tracked, err := exec.Command("git", "-C", dir, "ls-files", "--", name).Output()
	if err != nil {
		return Env{}, fmt.Errorf("checking whether %s is tracked: %w", envFile, err)
	}
	if strings.TrimSpace(string(tracked)) != "" {
		return Env{}, fmt.Errorf("refusing to read %s: it is tracked by git", envFile)
	}
	f, err := os.Open(abs)
	if err != nil {
		return Env{}, fmt.Errorf("reading %s: %w", envFile, err)
	}
	defer func() { _ = f.Close() }()
	env := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export "), "=")
		if k = strings.TrimSpace(k); ok && (k == TeamName || k == ProjectName || k == CLIName || k == ScopeName) {
			env[k] = envValue(v)
		}
	}
	if err := sc.Err(); err != nil {
		return Env{}, err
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
