// Command prbody fails when a pull request body does not follow
// .github/pull_request_template.md. It reads the body from a GitHub
// pull_request event payload (--event) or a plain file (--body).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/darrelldoesdevops/content-analytics/internal/prbody"
)

const usage = "usage: prbody --event FILE | --body FILE"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "prbody:", err)
		os.Exit(1)
	}
}

func run(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("prbody", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	event := fs.String("event", "", "read the body from a GitHub pull_request event payload FILE")
	bodyFile := fs.String("body", "", "read the body from FILE")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if fs.NArg() > 0 || (*event == "") == (*bodyFile == "") {
		return errors.New(usage)
	}
	body, err := readBody(*event, *bodyFile)
	if err != nil {
		return err
	}
	if problems := prbody.Check(body); len(problems) > 0 {
		return fmt.Errorf("the pull request body does not follow .github/pull_request_template.md:\n- %s", strings.Join(problems, "\n- "))
	}
	_, err = fmt.Fprintln(w, "the pull request body follows .github/pull_request_template.md")
	return err
}

func readBody(event, bodyFile string) (string, error) {
	if bodyFile != "" {
		raw, err := os.ReadFile(bodyFile)
		return string(raw), err
	}
	raw, err := os.ReadFile(event)
	if err != nil {
		return "", err
	}
	var payload struct {
		PullRequest *struct {
			Body *string `json:"body"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("reading %s: %w", event, err)
	}
	if payload.PullRequest == nil {
		return "", fmt.Errorf("%s is not a pull_request event payload", event)
	}
	if payload.PullRequest.Body == nil {
		return "", nil
	}
	return *payload.PullRequest.Body, nil
}
