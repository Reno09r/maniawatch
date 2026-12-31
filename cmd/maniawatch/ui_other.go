//go:build !windows

package main

import (
	"context"
	"os"

	"github.com/Reno09r/maniawatch/internal/lang"
)

func detach(string) (*os.File, error) { return nil, nil }

func alert(string) {}

// The macOS menu bar needs cgo, and releases are built without it, so there is no icon here.
func tray(ctx context.Context, _ func(), _ lang.Lang, _ string) { <-ctx.Done() }
