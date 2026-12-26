//go:build darwin

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hmjz100/blackpie/internal/appdir"
	"github.com/hmjz100/blackpie/internal/datamove"
	"github.com/hmjz100/blackpie/internal/settings"
	"github.com/hmjz100/blackpie/internal/testenv"
)

// TestDarwinDataStartupThenMigrateEndToEnd runs the real macOS Main() startup
// sequence with a .app bundle executable: datamove.Start takes flock leases in
// ~/.config/blackpie, ~/.cache/blackpie and ~/Library/Caches/blackpie, and
// settings.Migrate still carries every legacy blackpie folder across.
func TestDarwinDataStartupThenMigrateEndToEnd(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	testenv.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")

	exe := filepath.Join(root, "Apps", "Blackpie.app", "Contents", "MacOS", "blackpie")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	appdir.UseExecutable(exe)
	t.Cleanup(func() { appdir.UseExecutable("") })

	writeFile := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(home, ".config", "blackpie", "providers.json"), `{"providers":[{"id":"darwin-live"}]}`)
	writeFile(filepath.Join(home, ".cache", "blackpie", "catalog.json"), `{"ok":1}`)
	writeFile(filepath.Join(home, "Library", "Caches", "blackpie", "market.json"), `{"ok":2}`)
	writeFile(filepath.Join(home, "Library", "Logs", "blackpie", "serve.log"), "ok-log")

	lease, err := datamove.Start(exe)
	if err != nil {
		t.Fatalf("datamove.Start: %v", err)
	}
	defer lease()

	if !settings.Migrate() {
		t.Fatal("settings.Migrate returned false after macOS datamove.Start")
	}
	if b, err := os.ReadFile(filepath.Join(home, ".config", "blackpie", "providers.json")); err != nil || !strings.Contains(string(b), `"darwin-live"`) {
		t.Fatalf("providers.json lost on macOS startup: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, ".cache", "blackpie", "catalog.json")); err != nil || string(b) != `{"ok":1}` {
		t.Fatalf("~/.cache/blackpie lost on macOS startup: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, "Library", "Caches", "blackpie", "market.json")); err != nil || string(b) != `{"ok":2}` {
		t.Fatalf("~/Library/Caches/blackpie lost on macOS startup: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, "Library", "Logs", "blackpie", "serve.log")); err != nil || string(b) != "ok-log" {
		t.Fatalf("~/Library/Logs/blackpie lost on macOS startup: %q, %v", b, err)
	}
}
