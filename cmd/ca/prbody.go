package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/darrelldoesdevops/content-analytics/internal/prbody"
)

func prbodyCommand(fs *flag.FlagSet, args []string, out *printer) error {
	event := fs.String("event", "", "read the body from a GitHub pull_request event payload FILE")
	bodyFile := fs.String("body", "", "read the body from FILE")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	if (*event == "") == (*bodyFile == "") {
		return errors.New("prbody takes exactly one of --event FILE or --body FILE\n" + usage)
	}
	var body string
	if *event != "" {
		raw, err := os.ReadFile(*event)
		if err != nil {
			return err
		}
		var payload struct {
			PullRequest *struct {
				Body *string `json:"body"`
			} `json:"pull_request"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return fmt.Errorf("reading %s: %w", *event, err)
		}
		if payload.PullRequest == nil {
			return fmt.Errorf("%s is not a pull_request event payload", *event)
		}
		if payload.PullRequest.Body != nil {
			body = *payload.PullRequest.Body
		}
	} else {
		raw, err := os.ReadFile(*bodyFile)
		if err != nil {
			return err
		}
		body = string(raw)
	}
	if problems := prbody.Check(body); len(problems) > 0 {
		return fmt.Errorf("the pull request body does not follow .github/pull_request_template.md:\n- %s", strings.Join(problems, "\n- "))
	}
	out.printf("the pull request body follows .github/pull_request_template.md\n")
	return nil
}
