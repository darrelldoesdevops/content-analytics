//go:build !verify

package main

import "github.com/darrelldoesdevops/content-analytics/internal/verify"

func init() { passFlags = append(passFlags, verify.TikTokFakeFlag) }
