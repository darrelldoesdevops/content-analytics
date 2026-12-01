package checkout

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

// HomebrewCLI is where Homebrew puts the Vercel CLI. ca pass looks there
// before PATH because the LaunchAgent's PATH is minimal.
const HomebrewCLI = "/opt/homebrew/bin/vercel"

// CLITimeout is how long one Vercel CLI request may run before ca stops it.
const CLITimeout = time.Minute

const signIn = "run `vercel login`"

var errorLine = regexp.MustCompile(`(?m)^Error: (.*) \((\d{3})\)\s*$`)

// FindCLI is the Vercel CLI to run: the VERCEL_CLI in .env when it is set,
// else HomebrewCLI, else vercel on PATH.
func FindCLI(configured string) (string, error) { return findCLI(configured, HomebrewCLI) }

func findCLI(configured, homebrew string) (string, error) {
	if configured != "" {
		if executable(configured) {
			return configured, nil
		}
		return "", fmt.Errorf("no Vercel CLI at %s, the %s in %s; fix it, then %s", configured, CLIName, EnvFile, signIn)
	}
	if executable(homebrew) {
		return homebrew, nil
	}
	if p, err := exec.LookPath("vercel"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("no Vercel CLI at %s or on PATH; install it, then %s", homebrew, signIn)
}

func executable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

type refusal struct {
	status  int
	message string
}

var signInPrompts = []string{"Starting login flow", "oauth/device", "user_code", "Waiting for authentication", "Please log in", "No existing credentials", "vercel login"}

var scopeErrors = []string{"The specified scope does not exist", "You do not have access to the specified"}

var agentMarkers = map[string]bool{
	"AI_AGENT": true, "CLAUDECODE": true, "CLAUDE_CODE": true, "CLAUDE_CODE_IS_COWORK": true,
	"CURSOR_TRACE_ID": true, "CURSOR_AGENT": true, "GEMINI_CLI": true, "CODEX_SANDBOX": true,
	"CODEX_CI": true, "CODEX_THREAD_ID": true, "ANTIGRAVITY_AGENT": true, "AUGMENT_AGENT": true,
	"OPENCODE_CLIENT": true, "REPL_ID": true, "COPILOT_MODEL": true, "COPILOT_ALLOW_ALL": true,
	"COPILOT_GITHUB_TOKEN": true,
}

func cliEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if agentMarkers[k] || k == "CI" || k == "FORCE_TTY" || k == "VERCEL_TOKEN" {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "CI=1")
}

type watched struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	prompted *atomic.Bool
	stop     context.CancelFunc
}

func (w *watched) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for _, s := range signInPrompts {
		if bytes.Contains(w.buf.Bytes(), []byte(s)) {
			w.prompted.Store(true)
			w.stop()
			break
		}
	}
	return len(p), nil
}

func (w *watched) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func get(cli, scope, path string, timeout time.Duration) (json.RawMessage, *refusal, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var prompted atomic.Bool
	stdout := &watched{prompted: &prompted, stop: cancel}
	stderr := &watched{prompted: &prompted, stop: cancel}
	cmd := exec.CommandContext(ctx, cli, "api", path, "--raw", "--no-color", "--scope", scope)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, stdout, stderr
	cmd.Env = cliEnv()
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	out := stderr.String() + "\n" + stdout.String()
	switch {
	case prompted.Load():
		return nil, nil, pass.Skip("the Vercel CLI is not logged in or its login expired, and ca never signs in for it; " + signIn)
	case ctx.Err() != nil:
		return nil, nil, pass.Skip(fmt.Sprintf("the Vercel CLI gave no answer within %s; %s if it is signed out", timeout, signIn))
	case err == nil:
		body, ok := jsonBody([]byte(stdout.String()))
		if !ok {
			return nil, nil, fmt.Errorf("the Vercel CLI's answer is not JSON of at most %d bytes", maxBody)
		}
		return body, nil, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return nil, nil, pass.Skip(fmt.Sprintf("could not run the Vercel CLI at %s; install it, then %s", cli, signIn))
	}
	for _, e := range scopeErrors {
		if strings.Contains(out, e) {
			return nil, nil, pass.Skip(fmt.Sprintf("the Vercel CLI cannot use the scope %s; set %s or %s in %s to the checkout's team, or %s as a member of it", scope, ScopeName, TeamName, EnvFile, signIn))
		}
	}
	var r refusal
	if m := errorLine.FindStringSubmatch(out); m != nil {
		r.status, _ = strconv.Atoi(m[2])
		r.message = m[1]
	}
	switch r.status {
	case 401, 403:
		return nil, nil, pass.Skip(fmt.Sprintf("Vercel refused the Vercel CLI's login (%d); %s as an account that can read the checkout project", r.status, signIn))
	case 0:
		return nil, nil, fmt.Errorf("the Vercel CLI exited with %d and no Vercel status", exit.ExitCode())
	}
	return nil, &r, nil
}

func jsonBody(out []byte) (json.RawMessage, bool) {
	i := bytes.IndexByte(out, '{')
	if i < 0 || len(out) > maxBody {
		return nil, false
	}
	var body json.RawMessage
	if json.NewDecoder(bytes.NewReader(out[i:])).Decode(&body) != nil {
		return nil, false
	}
	return body, true
}
