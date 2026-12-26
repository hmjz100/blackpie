//go:build darwin

package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hmjz100/blackpie/internal/appdir"
	"github.com/hmjz100/blackpie/internal/testenv"
)

// TestDarwinMigrateNativePathsAndRuntimeLease exercises real macOS path
// resolution (os.UserCacheDir → ~/Library/Caches/blackpie, ~/Library/Logs/blackpie,
// ~/.config/blackpie, ~/.cache/blackpie) with pre-created .blackpie-runtime lease
// folders, POSIX symlinks, and bootstrap-only empty-launch recovery.
func TestDarwinMigrateNativePathsAndRuntimeLease(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	testenv.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Cleanup(func() { appdir.UseExecutable("") })
	appdir.UseExecutable("")

	writeFile := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Verify real macOS appdir targets match ~/Library/{Caches,Logs}/blackpie.
	sysCache, err := appdir.InstalledSystemCache()
	if err != nil {
		t.Fatalf("InstalledSystemCache: %v", err)
	}
	wantSysCache := filepath.Join(home, "Library", "Caches", "blackpie")
	if filepath.Clean(sysCache) != filepath.Clean(wantSysCache) {
		t.Fatalf("InstalledSystemCache() = %q, want %q", sysCache, wantSysCache)
	}
	wantLogs := filepath.Join(home, "Library", "Logs", "blackpie")
	if filepath.Clean(appdir.Logs()) != filepath.Clean(wantLogs) {
		t.Fatalf("Logs() = %q, want %q", appdir.Logs(), wantLogs)
	}

	// Seed legacy macOS blackpie files, including a folder-linked skill symlink.
	extSkill := filepath.Join(home, "dev", "my-skill")
	writeFile(filepath.Join(extSkill, "SKILL.md"), "---\nname: my-skill\n---\nbody\n")
	writeFile(filepath.Join(home, ".config", "blackpie", "providers.json"), `{"providers":[{"id":"mac-p1"}]}`)
	writeFile(filepath.Join(home, ".config", "blackpie", "settings.json"), `{"theme":"dark"}`)
	writeFile(filepath.Join(home, ".config", "blackpie", "plugins.yml"), "custom: true\n")
	writeFile(filepath.Join(home, ".config", "blackpie", ".blackpie-runtime", "run-live"), "stale")
	srcSkillLink := filepath.Join(home, ".config", "blackpie", "library", "skills", "my-skill")
	if err := os.MkdirAll(filepath.Dir(srcSkillLink), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extSkill, srcSkillLink); err != nil {
		t.Fatal(err)
	}
	writeFile(filepath.Join(home, ".cache", "blackpie", "catalog.json"), `{"mac":true}`)
	writeFile(filepath.Join(home, "Library", "Caches", "blackpie", "market.json"), `{"v":2}`)
	writeFile(filepath.Join(home, "Library", "Logs", "blackpie", "serve.log"), "daemon-log\n")

	// Simulate datamove.Start + an empty first launch having already populated
	// .blackpie-runtime and bootstrap files in ~/.config/blackpie and caches.
	writeFile(filepath.Join(home, ".config", "blackpie", ".blackpie-runtime", "run-live"), "live-lease")
	writeFile(filepath.Join(home, ".config", "blackpie", "plugins.yml"), "default: true\n")
	writeFile(filepath.Join(home, ".config", "blackpie", "install-id"), "tmp-id\n")
	writeFile(filepath.Join(home, ".config", "blackpie", "app-abcdef012345.lock"), "")
	writeFile(filepath.Join(home, ".config", "blackpie", "library.json"), `{"instructions":{"agents":[]},"mcp":[],"skills":[]}`)
	writeFile(filepath.Join(home, ".cache", "blackpie", ".blackpie-runtime", "run-live"), "live-lease")
	writeFile(filepath.Join(wantSysCache, ".blackpie-runtime", "run-live"), "live-lease")

	if !Migrate() {
		t.Fatal("Migrate() returned false on macOS with runtime + bootstrap-only destination")
	}

	if b, err := os.ReadFile(filepath.Join(home, ".config", "blackpie", "providers.json")); err != nil || !strings.Contains(string(b), `"mac-p1"`) {
		t.Fatalf("providers.json not migrated: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, ".config", "blackpie", "plugins.yml")); err != nil || string(b) != "custom: true\n" {
		t.Fatalf("plugins.yml not recovered: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, ".config", "blackpie", ".blackpie-runtime", "run-live")); err != nil || string(b) != "live-lease" {
		t.Fatalf("live runtime lease overwritten: %q, %v", b, err)
	}
	dstSkillLink := filepath.Join(home, ".config", "blackpie", "library", "skills", "my-skill")
	if to, err := os.Readlink(dstSkillLink); err != nil || filepath.Clean(to) != filepath.Clean(extSkill) {
		t.Fatalf("migrated symlink = %q (%v), want %q", to, err, extSkill)
	}
	if b, err := os.ReadFile(filepath.Join(home, ".cache", "blackpie", "catalog.json")); err != nil || string(b) != `{"mac":true}` {
		t.Fatalf("~/.cache/blackpie not migrated: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(wantSysCache, "market.json")); err != nil || string(b) != `{"v":2}` {
		t.Fatalf("~/Library/Caches/blackpie not migrated: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(wantLogs, "serve.log")); err != nil || string(b) != "daemon-log\n" {
		t.Fatalf("~/Library/Logs/blackpie not migrated: %q, %v", b, err)
	}

	// Second run must be a no-op once user data is present.
	writeFile(filepath.Join(home, ".config", "blackpie", "providers.json"), `{"providers":[{"id":"kept"}]}`)
	if Migrate() {
		t.Fatal("second Migrate() unexpectedly ran after user data existed")
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".config", "blackpie", "providers.json")); !strings.Contains(string(b), `"kept"`) {
		t.Fatalf("user data overwritten on second Migrate(): %q", b)
	}
}
