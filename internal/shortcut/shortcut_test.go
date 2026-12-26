package shortcut

import (
	"strings"
	"testing"
)

func TestTarget(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Tools\blackpie-windows-amd64.exe`:          `C:\Tools\blackpie-windows-amd64.exe`,
		`C:\Tools\blackpie.exe.old`:                    `C:\Tools\blackpie.exe`,
		`C:\Tools\blackpie.exe.old-3`:                  `C:\Tools\blackpie.exe`,
		`C:\Tools\blackpie.exe.new`:                    `C:\Tools\blackpie.exe`,
		`C:\Tools\BLACKPIE.EXE.OLD`:                    `C:\Tools\BLACKPIE.EXE`,
		`C:\old\blackpie.exe`:                          `C:\old\blackpie.exe`,
		`C:\Tools\blackpie.exe.older`:                  `C:\Tools\blackpie.exe.older`,
		`/usr/local/bin/blackpie`:                      `/usr/local/bin/blackpie`,
		`C:\Users\me\Downloads\blackpie (1).exe.old-2`: `C:\Users\me\Downloads\blackpie (1).exe`,
	} {
		if got := Target(in); got != want {
			t.Errorf("Target(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStale(t *testing.T) {
	exe := "/tools/blackpie.exe"
	for _, c := range []struct {
		target, dir string
		stale       bool
	}{
		{"", "", true},                              // no shortcut yet
		{"/tools/blackpie.exe", "/tools", false},    // already this one
		{"/TOOLS/Blackpie.EXE", "/Tools/", false},   // the same, in another case
		{"/downloads/blackpie.exe", "/tools", true}, // the exe was moved
		{"/tools/blackpie.exe", "/downloads", true}, // starts in another folder
		{"/tools/blackpie.exe", "", true},           // in no folder
	} {
		if got := Stale(c.target, c.dir, exe); got != c.stale {
			t.Errorf("Stale(%q, %q) = %v, want %v", c.target, c.dir, got, c.stale)
		}
	}
}

// Installed apps runs the exe it names, quoted, with the arguments the
// CLI opens the window on (the path has spaces under a user's name).
func TestUninstallCommand(t *testing.T) {
	got := UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\blackpie\blackpie.exe`)
	want := `"C:\Users\Ann Lee\AppData\Local\Programs\blackpie\blackpie.exe" uninstall --window`
	if got != want {
		t.Fatalf("UninstallCommand = %s, want %s", got, want)
	}
}

// An entry is blackpie's when its UninstallString is the one blackpie writes,
// whatever the path; another app's under the same name is not: Tauri's
// NSIS installer (newdee.Blackpie) runs its uninstall.exe.
func TestOwnUninstall(t *testing.T) {
	for cmd, want := range map[string]bool{
		UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\blackpie\blackpie.exe`): true,
		UninstallCommand(`D:\Tools\blackpie-windows-amd64.exe`):                           true,
		`"C:\Users\ann\AppData\Local\blackpie\uninstall.exe"`:                             false,
		`"C:\Users\ann\AppData\Local\blackpie\uninstall.exe" /S`:                          false,
		`C:\Tools\blackpie.exe uninstall --window`:                                        false,
		`"C:\a" "C:\b.exe" uninstall --window`:                                            false,
		`" uninstall --window`:                                                            false,
		"":                                                                                false,
	} {
		if got := OwnUninstall(cmd); got != want {
			t.Errorf("OwnUninstall(%s) = %v, want %v", cmd, got, want)
		}
	}
}

// winget takes an Installed apps entry for the package whose product code
// is the entry's key name, or whose name and publisher are the entry's.
// Under "blackpie" it was newdee.Blackpie's (product code "blackpie"), and
// `winget upgrade` installed that app beside blackpie (liushiqi on X). The
// names below are winget's own for packages that aren't blackpie, read from
// its index (cdn.winget.microsoft.com/cache/source2.msix, 2026-12-03).
func TestInstalledAppsEntryIsNoOtherPackages(t *testing.T) {
	for _, code := range []string{"blackpie"} { // newdee.Blackpie
		if strings.EqualFold(ProductCode, code) {
			t.Errorf("ProductCode %q is another package's in winget", ProductCode)
		}
	}
	// name "blackpie" with publisher "blinue" (Blinue.Blackpie) and "dfine"
	// (newdee.Blackpie): the publisher alone tells them apart
	for _, pub := range []string{"blinue", "dfine"} {
		if strings.EqualFold(Publisher, pub) {
			t.Errorf("Publisher %q is another blackpie's in winget", Publisher)
		}
	}
	if !strings.EqualFold(LegacyProductCode, "blackpie") {
		t.Errorf("LegacyProductCode = %q: the entry older blackpies wrote is blackpie", LegacyProductCode)
	}
}
