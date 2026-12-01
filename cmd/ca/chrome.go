package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
	"github.com/darrelldoesdevops/content-analytics/internal/chrome"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok"
)

func init() { passFlags = append(passFlags, tiktokCollectors) }

func profileDir(data string) (string, error) {
	abs, err := filepath.Abs(data)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(abs), chrome.ProfileDir), nil
}

func tiktokCollectors(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	return func() ([]pass.Collector, error) {
		data := fs.Lookup("data").Value.String()
		profile, err := profileDir(data)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(profile); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		b := chrome.NewOnDemand(profile)
		return []pass.Collector{tiktok.New(b, tiktok.Home, tiktok.HandleFrom(checkout.EnvFile)), tiktok.NewExport(b, tiktok.Home, data)}, nil
	}
}

func login(fs *flag.FlagSet, data *string, args []string, out *printer) error {
	pos, err := parse(fs, args, 1)
	if err != nil {
		return err
	}
	if pos[0] != "tiktok" {
		return fmt.Errorf("ca login takes tiktok, not %q\n%s", pos[0], usage)
	}
	profile, err := profileDir(*data)
	if err != nil {
		return err
	}
	return locked(*data, "login", func() error {
		if err := os.MkdirAll(profile, 0o700); err != nil {
			return err
		}
		out.printf("log in to TikTok in the Chrome window on %s; it closes once the login is saved (10 minutes at most)\n", profile)
		if err := chrome.Login(profile, tiktok.Home+tiktok.LoginPage, tiktok.SessionCookie, 10*time.Minute, 2*time.Second); err != nil {
			return err
		}
		out.printf("logged in to TikTok; ca pass now reads TikTok Studio through %s\n", profile)
		return nil
	})
}
