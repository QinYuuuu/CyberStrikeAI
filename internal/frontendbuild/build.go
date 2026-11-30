package frontendbuild

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Ensure builds the frontend for a source installation whose assets are missing.
// Release packages and Docker images already include the assets.
func Ensure(ctx context.Context, root string) error {
	if info, err := os.Stat(filepath.Join(root, "web", "static", "app", "index.html")); err == nil && info.Size() > 0 {
		return nil
	}
	return Build(ctx, root)
}

// Build replaces the served assets after a complete build. Installations without
// frontend source are already packaged or use the API alone.
func Build(ctx context.Context, root string) error {
	source := filepath.Join(root, "web", "frontend")
	if _, err := os.Stat(filepath.Join(source, "package.json")); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return install(root, func(built string) error {
		for _, args := range [][]string{{"ci", "--include=dev", "--no-audit", "--no-fund"}, {"run", "build", "--", "--outDir", built}} {
			cmd := exec.CommandContext(ctx, "npm", args...)
			if runtime.GOOS == "windows" {
				cmd = exec.CommandContext(ctx, "cmd.exe", append([]string{"/d", "/c", "npm"}, args...)...)
			}
			cmd.Dir = source
			if output, err := cmd.CombinedOutput(); err != nil {
				message := strings.TrimSpace(string(output))
				if len(message) > 4000 {
					message = message[len(message)-4000:]
				}
				return fmt.Errorf("frontend build requires Node.js 22 and npm: %w\n%s", err, message)
			}
		}
		return ctx.Err()
	})
}

// Restore installs a saved frontend without running a build or accessing npm.
func Restore(root, snapshot string) error {
	return install(root, func(built string) error { return os.CopyFS(built, os.DirFS(snapshot)) })
}

func install(root string, prepare func(string) error) error {
	static, err := filepath.Abs(filepath.Join(root, "web", "static"))
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(static, ".app-build-")
	if err != nil {
		return err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	built := filepath.Join(stage, "app")
	if err := prepare(built); err != nil {
		return err
	}
	if info, err := os.Stat(filepath.Join(built, "index.html")); err != nil || info.Size() == 0 {
		return fmt.Errorf("prepared frontend contains no index.html")
	}

	live := filepath.Join(static, "app")
	previous := filepath.Join(stage, "previous")
	if err := os.Rename(live, previous); os.IsNotExist(err) {
		return os.Rename(built, live)
	} else if err != nil {
		return err
	}
	if err := os.Rename(built, live); err != nil {
		if restoreErr := os.Rename(previous, live); restoreErr != nil {
			keepStage = true
			return errors.Join(err, fmt.Errorf("restore previous frontend from %s: %w", previous, restoreErr))
		}
		return err
	}
	return nil
}
