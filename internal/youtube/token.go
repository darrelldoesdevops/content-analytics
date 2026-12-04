package youtube

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

// TokenFile is the OAuth token in the credential folder New is given, as the
// content creation repo's yt-auth.mjs writes it. The refresh token in it does
// not expire while it is used (issue #23); each pass trades it for a new
// access token and writes that back here, and nowhere else.
const TokenFile = ".yt-token.json"

// SecretPattern names the OAuth client file in the credential folder.
const SecretPattern = "client_secret*.json"

// LogInAgain is the reason YouTube is skipped when Google refuses the token.
const LogInAgain = "log in to YouTube again"

func secretPath(root string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var found []string
	for _, e := range entries {
		if ok, _ := filepath.Match(SecretPattern, e.Name()); ok {
			found = append(found, filepath.Join(root, e.Name()))
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%d files match %s in %s; keep one", len(found), SecretPattern, root)
}

type client struct {
	id, secret string
}

func readClient(path string) (client, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return client{}, err
	}
	var f struct {
		Installed *struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		} `json:"installed"`
		Web *struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		} `json:"web"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return client{}, fmt.Errorf("%s is not an OAuth client file", filepath.Base(path))
	}
	cfg := f.Installed
	if cfg == nil {
		cfg = f.Web
	}
	if cfg == nil || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return client{}, fmt.Errorf("%s has no installed or web client id and secret", filepath.Base(path))
	}
	return client{id: cfg.ClientID, secret: cfg.ClientSecret}, nil
}

func (c *Collector) refresh(now time.Time) (string, time.Time, error) {
	secret, err := secretPath(c.root)
	if err == nil && secret == "" {
		err = fmt.Errorf("no %s in %s", SecretPattern, c.root)
	}
	if err != nil {
		return "", time.Time{}, err
	}
	cl, err := readClient(secret)
	if err != nil {
		return "", time.Time{}, err
	}
	path := filepath.Join(c.root, TokenFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", time.Time{}, pass.Skip(LogInAgain + ": " + TokenFile + " is missing; copy it from the content creation repo or sign in with its scripts/yt-auth.mjs")
	}
	if err != nil {
		return "", time.Time{}, err
	}
	saved := map[string]json.RawMessage{}
	var refreshToken string
	if json.Unmarshal(b, &saved) != nil || json.Unmarshal(saved["refresh_token"], &refreshToken) != nil || refreshToken == "" {
		return "", time.Time{}, pass.Skip(LogInAgain + ": " + TokenFile + " holds no refresh token")
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {cl.id},
		"client_secret": {cl.secret},
		"refresh_token": {refreshToken},
	}
	resp, err := c.HTTP.PostForm(c.TokenURL, form)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return "", time.Time{}, fmt.Errorf("refreshing the YouTube token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("refreshing the YouTube token: %w", err)
	}
	var got struct {
		AccessToken  string  `json:"access_token"`
		ExpiresIn    float64 `json:"expires_in"`
		RefreshToken string  `json:"refresh_token"`
		Scope        string  `json:"scope"`
		TokenType    string  `json:"token_type"`
		Error        string  `json:"error"`
	}
	_ = json.Unmarshal(body, &got)
	if resp.StatusCode != http.StatusOK || got.AccessToken == "" {
		switch got.Error {
		case "invalid_grant", "unauthorized_client":
			return "", time.Time{}, pass.Skip(LogInAgain)
		case "":
			return "", time.Time{}, fmt.Errorf("refreshing the YouTube token: HTTP %d", resp.StatusCode)
		}
		return "", time.Time{}, fmt.Errorf("refreshing the YouTube token: HTTP %d %s", resp.StatusCode, got.Error)
	}

	expires := now.Add(time.Duration(got.ExpiresIn) * time.Second)
	set := map[string]any{"access_token": got.AccessToken, "expiry_date": expires.UnixMilli()}
	if got.RefreshToken != "" {
		set["refresh_token"] = got.RefreshToken
	}
	if got.Scope != "" {
		set["scope"] = got.Scope
	}
	if got.TokenType != "" {
		set["token_type"] = got.TokenType
	}
	for k, v := range set {
		if saved[k], err = json.Marshal(v); err != nil {
			return "", time.Time{}, err
		}
	}
	out, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return "", time.Time{}, err
	}
	if err := writePrivate(path, append(out, '\n')); err != nil {
		return "", time.Time{}, fmt.Errorf("writing %s: %w", TokenFile, err)
	}
	return got.AccessToken, expires, nil
}

func writePrivate(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".yt-token-tmp-*.json")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	err = f.Chmod(0o600)
	if err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
