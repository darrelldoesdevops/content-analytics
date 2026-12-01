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
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

// HomebrewCLI is where Homebrew puts the Vercel CLI. ca pass looks there
// before PATH because the LaunchAgent's PATH is minimal.
const HomebrewCLI = "/opt/homebrew/bin/vercel"

// CLITimeout is how long one Vercel CLI request may run before ca stops it,
// for example while a signed-out CLI waits for a sign-in.
const CLITimeout = 2 * time.Minute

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

func get(cli, path string, timeout time.Duration) (json.RawMessage, *refusal, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "api", path, "--raw", "--no-color")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, nil, pass.Skip(fmt.Sprintf("the Vercel CLI gave no answer within %s; if it is waiting for a sign-in, %s", timeout, signIn))
	}
	if err == nil {
		body, ok := jsonBody(stdout.Bytes())
		if !ok {
			return nil, nil, fmt.Errorf("the Vercel CLI's answer is not JSON of at most %d bytes", maxBody)
		}
		return body, nil, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return nil, nil, pass.Skip(fmt.Sprintf("could not run the Vercel CLI at %s; install it, then %s", cli, signIn))
	}
	out := stderr.String() + "\n" + stdout.String()
	var r refusal
	if m := errorLine.FindStringSubmatch(out); m != nil {
		r.status, _ = strconv.Atoi(m[2])
		r.message = m[1]
	}
	switch {
	case r.status == 401 || r.status == 403:
		return nil, nil, pass.Skip(fmt.Sprintf("Vercel refused the Vercel CLI's login (%d); %s as an account that can read the checkout project", r.status, signIn))
	case strings.Contains(out, "vercel login") || strings.Contains(out, "No existing credentials"):
		return nil, nil, pass.Skip("the Vercel CLI is not logged in or its login expired; " + signIn)
	case r.status == 0:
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
