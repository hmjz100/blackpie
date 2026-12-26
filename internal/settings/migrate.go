package settings

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/hmjz100/blackpie/internal/appdir"
)

// webMigrateSkip matches Chromium caches and lockfiles that must not be
// copied when migrating a legacy Windows WebView2 profile into
// %LOCALAPPDATA%\blackpie\webview2.
var webMigrateSkip = []string{
	"Cache", "Code Cache", "GPUCache", "ShaderCache", "GrShaderCache",
	"GraphiteDawnCache", "GPUPersistentCache", "DawnCache", "DawnGraphiteCache",
	"DawnWebGPUCache", "Crashpad", "BrowserMetrics", "BrowserMetrics-spare.pma",
	"CrashpadMetrics-active.pma", "component_crx_cache", "extensions_crx_cache",
	"lockfile",
}

// runtimeNames are the coordination folders datamove.Start creates in each
// data root before startUp runs settings.Migrate. They must neither block
// migration into an otherwise empty destination nor be copied from a legacy
// source over a live process's lease.
var runtimeNames = []string{".blackpie-runtime"}

// bootstrapConfigNames are files/folders that an unconfigured launch writes
// automatically (plugins.yml, install-id, startup quiet markers, generated
// keys, logs). A destination holding only these (plus runtime folders, lock
// files, or an empty library.json stub) has no user configuration yet, so a
// user who hit an empty first launch after the blackpie → blackpie rename still
// gets their legacy config carried over.
var bootstrapConfigNames = []string{
	"plugins.yml", "plugins.yml.bak",
	"install-id", "stats-sent",
	"start-menu-shortcut",
	"last-version", "updated-in-app", "whatsnew-quiet-day",
	"cli-behind-quiet", "restart-quiet",
	"redact.key", "wsl-key", "codex-title-key", "codex-agent-versions.json",
	"logs",
}

// Migrate carries the files of an install that predates the blackpie folder
// layout over across all operating systems:
//   - Config: ~/.config/blackpie (or dial) → ~/.config/blackpie
//   - Cache: ~/.cache/blackpie (or dial) → ~/.cache/blackpie
//   - macOS: ~/Library/Caches/blackpie → ~/Library/Caches/blackpie and
//     ~/Library/Logs/blackpie → ~/Library/Logs/blackpie
//   - Linux/Unix: $XDG_STATE_HOME/blackpie (~/.local/state/blackpie) → blackpie
//   - Windows: %LOCALAPPDATA%\blackpie → %LOCALAPPDATA%\blackpie\cache,
//     %LOCALAPPDATA%\blackpie\logs → %LOCALAPPDATA%\blackpie\logs, and legacy
//     %APPDATA%\<blackpie.exe|blackpie.exe|<exe>> WebView2 profiles →
//     %LOCALAPPDATA%\blackpie\webview2
//
// It copies rather than moves so older installs keep working, ignores the
// .blackpie-runtime lease folder created by datamove.Start, and never
// overwrites a destination that already holds user data. A portable blackpie
// has only its own data folder and copies nothing in. It reports whether the
// config directory was populated from a legacy folder.
func Migrate() bool {
	if Portable() != "" {
		return false
	}
	exe, _ := os.Executable()
	return migrateOn(runtime.GOOS, exe)
}

func migrateOn(goos, exe string) bool {
	if Portable() != "" {
		return false
	}
	home, _ := appdir.Home()

	cfgDir := Dir()
	cfgRoot := filepath.Dir(cfgDir)
	cfgMigrated := false
	for _, legacy := range []string{"blackpie", "dial"} {
		if copyConfigTree(filepath.Join(cfgRoot, legacy), cfgDir) {
			cfgMigrated = true
			break
		}
	}

	cacheDir := appdir.InstalledCache()
	cacheRoot := ""
	if x := appdir.Getenv("XDG_CACHE_HOME"); filepath.IsAbs(x) {
		cacheRoot = x
	} else if home != "" {
		cacheRoot = filepath.Join(home, ".cache")
	}
	skipInstallCache := func(rel string) bool {
		return rel == filepath.Join("bun", "install-cache")
	}
	if cacheRoot != "" {
		skipCache := skipInstallCache
		if goos == "windows" {
			if local := localAppDataDir(home); local != "" && appdir.SameCachePath(cacheRoot, local) {
				skipCache = func(rel string) bool {
					return rel == "logs" || rel == filepath.Join("bun", "install-cache")
				}
			}
		}
		for _, legacy := range []string{"blackpie", "dial"} {
			if copyTreeIfEmpty(filepath.Join(cacheRoot, legacy), cacheDir, skipCache) {
				break
			}
		}
	}

	switch goos {
	case "windows":
		if local := localAppDataDir(home); local != "" {
			dstSys := filepath.Join(local, appdir.AppName, "cache")
			for _, legacy := range []string{"blackpie", "dial"} {
				if copyTreeIfEmpty(filepath.Join(local, legacy), dstSys, func(rel string) bool {
					return rel == "logs" || rel == filepath.Join("bun", "install-cache")
				}) {
					break
				}
			}
			dstLogs := filepath.Join(local, appdir.AppName, "logs")
			for _, legacy := range []string{"blackpie", "dial"} {
				if copyTreeIfEmpty(filepath.Join(local, legacy, "logs"), dstLogs, nil) {
					break
				}
			}

			dstWeb := filepath.Join(local, appdir.AppName, "webview2")
			if appData := appdir.Getenv("APPDATA"); appData != "" {
				var candidates []string
				for _, name := range []string{"blackpie.exe", "blackpie.exe", filepath.Base(exe)} {
					if name == "" || name == "." || name == string(filepath.Separator) {
						continue
					}
					if !slices.ContainsFunc(candidates, func(s string) bool { return strings.EqualFold(s, name) }) {
						candidates = append(candidates, name)
					}
				}
				for _, name := range candidates {
					src := filepath.Join(appData, name)
					if fi, err := os.Stat(filepath.Join(src, "EBWebView")); err == nil && fi.IsDir() {
						if copyTreeIfEmpty(src, dstWeb, func(rel string) bool {
							return slices.Contains(webMigrateSkip, filepath.Base(rel))
						}) {
							break
						}
					}
				}
			}
		}
	case "darwin":
		if home != "" {
			sysRoot := filepath.Join(home, "Library", "Caches")
			dstSys := filepath.Join(sysRoot, appdir.AppName)
			for _, legacy := range []string{"blackpie", "dial"} {
				if copyTreeIfEmpty(filepath.Join(sysRoot, legacy), dstSys, skipInstallCache) {
					break
				}
			}
			logsRoot := filepath.Join(home, "Library", "Logs")
			dstLogs := filepath.Join(logsRoot, appdir.AppName)
			for _, legacy := range []string{"blackpie", "dial"} {
				if copyTreeIfEmpty(filepath.Join(logsRoot, legacy), dstLogs, nil) {
					break
				}
			}
		}
	default:
		stateRoot := ""
		if x := appdir.Getenv("XDG_STATE_HOME"); filepath.IsAbs(x) {
			stateRoot = x
		} else if home != "" {
			stateRoot = filepath.Join(home, ".local", "state")
		}
		if stateRoot != "" {
			dstLogs := filepath.Join(stateRoot, appdir.AppName)
			for _, legacy := range []string{"blackpie", "dial"} {
				if copyTreeIfEmpty(filepath.Join(stateRoot, legacy), dstLogs, nil) {
					break
				}
			}
		}
	}
	return cfgMigrated
}

func localAppDataDir(home string) string {
	if local := appdir.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
		return local
	}
	if home != "" {
		return filepath.Join(home, "AppData", "Local")
	}
	return ""
}

// copyConfigTree copies legacy config src into dst when dst has no user
// configuration yet (missing, runtime-only, or unconfigured bootstrap files)
// and src holds actual configuration data.
func copyConfigTree(src, dst string) bool {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return false
	}
	if !dirEmptyOrBootstrap(dst) {
		return false
	}
	if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
		return false
	}
	if dirEmptyOrBootstrap(src) {
		return false
	}
	return copyTreeInto(src, dst, nil)
}

// copyTreeIfEmpty copies src into dst when dst does not exist or holds only
// datamove's runtime folder, and src has at least one entry outside skip.
func copyTreeIfEmpty(src, dst string, skip func(rel string) bool) bool {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return false
	}
	if !dirEmptyOrRuntime(dst) {
		return false
	}
	if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
		return false
	}
	if !dirHasCopyableEntry(src, dst, skip) {
		return false
	}
	return copyTreeInto(src, dst, skip)
}

func dirHasCopyableEntry(src, dst string, skip func(rel string) bool) bool {
	dstRel, err := filepath.Rel(src, dst)
	if err != nil || dstRel == "." || dstRel == ".." || strings.HasPrefix(dstRel, ".."+string(filepath.Separator)) {
		dstRel = ""
	}
	found := false
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if dstRel != "" && rel == dstRel {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		first := strings.Split(rel, string(filepath.Separator))[0]
		if slices.Contains(runtimeNames, first) || isInstanceLock(rel) || skip != nil && skip(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		found = true
		return filepath.SkipAll
	})
	return err == nil && found
}

// dirEmptyOrRuntime reports whether dir does not exist or contains nothing
// beyond datamove's runtime folders.
func dirEmptyOrRuntime(dir string) bool {
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	for _, e := range es {
		if !slices.Contains(runtimeNames, e.Name()) {
			return false
		}
	}
	return true
}

// dirEmptyOrBootstrap reports whether dir does not exist or contains only
// runtime folders, lock files, empty library.json stub, and files created
// automatically during an unconfigured launch.
func dirEmptyOrBootstrap(dir string) bool {
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	for _, e := range es {
		name := e.Name()
		if slices.Contains(runtimeNames, name) || slices.Contains(bootstrapConfigNames, name) || isInstanceLock(name) {
			continue
		}
		if name == "library.json" && isEmptyLibraryStub(filepath.Join(dir, name)) {
			continue
		}
		return false
	}
	return true
}

func isInstanceLock(name string) bool {
	return strings.HasPrefix(name, "app-") && (strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".lock.shown"))
}

func isEmptyLibraryStub(p string) bool {
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return false
	}
	var stub struct {
		Instructions struct {
			Agents []string          `json:"agents"`
			Sets   []json.RawMessage `json:"sets"`
		} `json:"instructions"`
		MCP         []json.RawMessage          `json:"mcp"`
		Skills      []json.RawMessage          `json:"skills"`
		Projects    []json.RawMessage          `json:"projects"`
		Hooks       []json.RawMessage          `json:"hooks"`
		Subagents   []json.RawMessage          `json:"subagents"`
		Applied     map[string]json.RawMessage `json:"applied"`
		Away        []json.RawMessage          `json:"away"`
		SkillGroups []json.RawMessage          `json:"skillGroups"`
	}
	if json.Unmarshal(b, &stub) != nil {
		return false
	}
	return len(stub.Instructions.Agents) == 0 && len(stub.Instructions.Sets) == 0 &&
		len(stub.MCP) == 0 && len(stub.Skills) == 0 && len(stub.Projects) == 0 &&
		len(stub.Hooks) == 0 && len(stub.Subagents) == 0 && len(stub.Applied) == 0 &&
		len(stub.Away) == 0 && len(stub.SkillGroups) == 0
}

func isLinkType(mode fs.FileMode) bool {
	return mode&fs.ModeSymlink != 0 || (runtime.GOOS == "windows" && mode&fs.ModeIrregular != 0)
}

// copyTreeInto copies src into dst (files, directories, and symlinks/junctions),
// skipping runtime/lock entries and anything matched by skip. Errors are not
// reported: the worst case is a fresh start.
func copyTreeInto(src, dst string, skip func(rel string) bool) bool {
	copied := false
	_ = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		if rel != "." {
			dstRel, dstErr := filepath.Rel(src, dst)
			if dstErr == nil && dstRel != "." && dstRel != ".." &&
				!strings.HasPrefix(dstRel, ".."+string(filepath.Separator)) && rel == dstRel {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			first := strings.Split(rel, string(filepath.Separator))[0]
			if slices.Contains(runtimeNames, first) || isInstanceLock(rel) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if skip != nil && skip(rel) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		out := filepath.Join(dst, rel)
		// Check links before d.IsDir(): on Windows Go 1.23+, junctions report
		// ModeDir|ModeIrregular and must be recreated as links rather than walked.
		if rel != "." && isLinkType(d.Type()) {
			target, rerr := os.Readlink(p)
			if rerr == nil && target != "" {
				_ = os.MkdirAll(filepath.Dir(out), 0o755)
				_ = os.Remove(out)
				if makeLink(target, out) == nil {
					copied = true
				}
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if rel != "." {
				_ = os.MkdirAll(out, info.Mode().Perm())
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer in.Close()
		_ = os.MkdirAll(filepath.Dir(out), 0o755)
		f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return nil
		}
		defer f.Close()
		if _, err := io.Copy(f, in); err == nil {
			copied = true
		}
		return nil
	})
	return copied
}
