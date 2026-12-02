package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeLayoutFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
}

func layoutBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("launcher requires a POSIX shell")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is unavailable")
	}
	return bash
}

func TestRunScriptAppLayout(t *testing.T) {
	bash := layoutBash(t)
	script, err := os.ReadFile(filepath.Join("..", "..", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(script)), `main "$@"`) {
		t.Fatal("launcher entry point changed")
	}
	// Keep initialization, argument handling and exec real; avoid dependency installation.
	stubs := `
print_banner() { :; }
check_python() { :; }
check_go() { :; }
check_go_quiet() { :; }
prepare_frontend() { :; }
setup_python_env() { :; }
need_rebuild() { return 1; }
main "$@"
`
	for _, mode := range []string{"default", "--https", "--http", "--reset-admin-password"} {
		t.Run(mode, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "checkout with spaces")
			write := func(name, content string) { writeLayoutFixture(t, root, name, content) }
			write("run.sh", strings.TrimSuffix(strings.TrimSpace(string(script)), `main "$@"`)+stubs)
			write("config.example.yaml", "server: {}\n")
			write("app/config.yaml", "existing configuration\n")
			write("tools/default.yaml", "default tool\n")
			write("roles/default.yaml", "default role\n")
			write("app/roles/default.yaml", "custom role\n")
			write("scripts/build-pi-runtime.sh", "#!/bin/bash\nexit 0\n")
			write("web/static/app/index.html", "frontend\n")
			write("runtime/pi/dist/worker.js", "runtime\n")
			write("cyberstrike-ai", "#!/bin/bash\nprintf '%s\\n' \"$PWD\" \"$@\" > launch.txt\ntouch data/started\n")
			args := []string{filepath.Join(root, "run.sh")}
			wantMode := mode
			if mode == "default" {
				wantMode = "--https"
			} else {
				args = append(args, mode)
			}
			args = append(args, "-config", "custom.yaml")
			for attempt := 0; attempt < 2; attempt++ {
				cmd := exec.Command(bash, args...)
				cmd.Dir = t.TempDir()
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("run.sh: %v\n%s", err, output)
				}
			}
			wantLaunch := filepath.Join(root, "app") + "\n-config\n" + filepath.Join(root, "app/config.yaml") + "\n" + wantMode + "\n-config\ncustom.yaml\n"
			for name, want := range map[string]string{
				"app/launch.txt": wantLaunch, "app/config.yaml": "existing configuration\n",
				"app/tools/default.yaml": "default tool\n", "app/roles/default.yaml": "custom role\n",
				"app/web/static/app/index.html": "frontend\n", "app/runtime/pi/dist/worker.js": "runtime\n",
				"app/config.example.yaml": "server: {}\n", "app/data/started": "",
			} {
				got, err := os.ReadFile(filepath.Join(root, name))
				if err != nil || string(got) != want {
					t.Errorf("%s: got %q, error %v; want %q", name, got, err, want)
				}
			}
			for _, name := range []string{"config.yaml", "data", "tmp", "log", "chat_uploads"} {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Errorf("unexpected runtime path in repository root: %s (%v)", name, err)
				}
			}
		})
	}
}

func TestUpgradeSyncPreservesAppButUpdatesFrontend(t *testing.T) {
	bash := layoutBash(t)
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is unavailable")
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "upgrade.sh"))
	if err != nil {
		t.Fatal(err)
	}
	root, source := t.TempDir(), t.TempDir()
	writeLayoutFixture(t, root, "app/config.yaml", "private configuration")
	writeLayoutFixture(t, root, "app/data/state.db", "database contents")
	writeLayoutFixture(t, root, "app/skills/custom.md", "custom skill")
	writeLayoutFixture(t, root, "web/static/app/index.html", "old frontend")
	writeLayoutFixture(t, source, "web/static/app/index.html", "updated frontend content")
	writeLayoutFixture(t, source, "app/config.yaml", "must not overwrite")
	command := "set -euo pipefail\n" + extractShellFunction(t, string(script), "sync_code") + `
have_cmd() { command -v "$1" >/dev/null 2>&1; }
info() { :; }
ROOT_DIR=$1
PRESERVE_VENV=1
KNOWLEDGE_BASE_DIR=$ROOT_DIR/knowledge_base
BINARY_NAME=cyberstrike-ai
sync_code "$2" "$2"
`
	cmd := exec.Command(bash, "-c", command, "upgrade-layout-test", root, source)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sync_code: %v\n%s", err, output)
	}
	for name, want := range map[string]string{
		"app/config.yaml": "private configuration", "app/data/state.db": "database contents",
		"app/skills/custom.md": "custom skill", "web/static/app/index.html": "updated frontend content",
	} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, error %v; want %q", name, got, err, want)
		}
	}
}
