package appdir

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// UpgradedName is the file blackpie 0.2.0 and later leave in the data folder
// once they have moved it to their own format, in place. No 0.1.x writes
// it. Its being there is what counts: this blackpie then neither reads nor
// writes that folder, whatever the file holds. Going back to 0.1.x, which
// the newer blackpie does, removes it.
const UpgradedName = "blackpie-upgraded.json"

// upgradedFile is what the file may say, for the message only: the version
// that upgraded the folder and the command that goes back.
type upgradedFile struct {
	Version  string `json:"version"`
	Rollback string `json:"rollback"`
}

// CheckUpgraded says why blackpie run from exe can't open its data: a newer
// blackpie has upgraded it. It is asked before a move is settled, so it
// leaves Portable, which is decided once, undecided.
func CheckUpgraded(exe string) error {
	dir := Resolve(exe)
	if dir == "" {
		dir = installed()
	}
	return UpgradedIn(dir)
}

// UpgradedIn is CheckUpgraded for the data folder dir. A folder that can't
// be looked in may be an upgraded one, so that is an error too.
func UpgradedIn(dir string) error {
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, UpgradedName)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("can't tell whether a newer blackpie has upgraded %s: %w", dir, err)
	}
	var f upgradedFile
	if b, err := os.ReadFile(path); err != nil || json.Unmarshal(b, &f) != nil {
		f = upgradedFile{}
	}
	by, back := "a newer blackpie", "use the newer blackpie to go back to 0.1.x first"
	if plain(f.Version) {
		by = "blackpie " + f.Version
	}
	if plain(f.Rollback) {
		back = "go back to 0.1.x first with: " + f.Rollback
	}
	return fmt.Errorf("%s has upgraded the data in %s, which this older version can't use. Nothing was changed. Open the newer blackpie, or %s", by, dir, back)
}

// plain says whether s can go into a message and a system dialog as it is:
// one short line, with nothing a dialog's own language would read.
func plain(s string) bool {
	return s != "" && len(s) <= 200 && !strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsPrint(r) || strings.ContainsRune("\"\\<>&", r)
	})
}
