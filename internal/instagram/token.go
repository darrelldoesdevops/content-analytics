package instagram

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/secretfile"
)

// TokenFile is the ignored file at the repo root that holds the Business
// Integration System User access token Darrell generated in the App
// Dashboard: {"access_token": "...", "expires_at": "..."}. expires_at is
// needed only when the configuration's token expires; a token set to never
// expire has none. ca only reads this file: Meta's token management API needs
// business_management and the app secret, so there is nothing to refresh.
const TokenFile = ".ig-token.json"

// LoginAgain starts the reason a pass skips Instagram when the token is
// missing, expired or refused.
const LoginAgain = "log in to Instagram again"

type tokenFile struct {
	AccessToken string     `json:"access_token"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// TokenPath is where the token sits for the data folder dataDir: the repo
// root beside it.
func TokenPath(dataDir string) (string, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(abs), TokenFile), nil
}

// HasToken reports whether the token file exists, so the pass adds the
// collector only once Darrell has generated a token.
func HasToken(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func loginAgain(format string, args ...any) error {
	return pass.Skip(LoginAgain + ": " + fmt.Sprintf(format, args...))
}

func (c *Collector) accessToken(now time.Time) (string, error) {
	if c.token != "" {
		return c.token, nil
	}
	b, err := readToken(c.tokenPath)
	if err != nil {
		return "", err
	}
	var t tokenFile
	if err := json.Unmarshal(b, &t); err != nil || strings.TrimSpace(t.AccessToken) == "" {
		return "", loginAgain("%s does not hold an access_token", TokenFile)
	}
	if t.ExpiresAt != nil && !now.Before(*t.ExpiresAt) {
		return "", loginAgain("the token in %s expired on %s", TokenFile, t.ExpiresAt.Format(time.DateOnly))
	}
	c.token = strings.TrimSpace(t.AccessToken)
	return c.token, nil
}

func readToken(path string) ([]byte, error) {
	f, err := secretfile.Open(path)
	if errors.Is(err, secretfile.ErrNotIgnored) || errors.Is(err, secretfile.ErrTracked) {
		return nil, pass.Skip(err.Error())
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return nil, loginAgain("cannot read %s: %v", TokenFile, pathErr.Err)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, loginAgain("cannot read %s: %v", TokenFile, err)
	}
	return b, nil
}
