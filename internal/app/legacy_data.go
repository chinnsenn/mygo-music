// [INPUT]: The current app identity and allowlisted state from the former app.
// [OUTPUT]: Verified listener data published exclusively to the new data root.
// [POS]: The one-time startup import shared with the reset script.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"mygo-music/internal/local"
	"mygo-music/internal/lyrics/source"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

const legacyImportMarker = ".legacy-imported"

// migrateLegacyData imports state only from the same release channel. MyGo's
// PathUserData is the platform's user config directory joined with App.Name().
func migrateLegacyData() error {
	name := mygo.App.Name()
	var former string
	switch name {
	case "Versebay":
		former = "MyGo Music"
	case "Versebay Dev":
		former = "MyGo Music Dev"
	default:
		return nil
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err == nil {
		err = importLegacyData(dir, former)
	}
	if err != nil {
		return fmt.Errorf("importing legacy music data: %w", err)
	}
	return nil
}

func importLegacyData(dir, former string) error {
	dir = filepath.Clean(dir)
	parent, err := os.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return err
	}
	defer parent.Close()
	dest, err := openImportDir(parent, filepath.Base(dir))
	if err != nil || dest == nil {
		return err
	}
	defer dest.Close()
	if exists, err := importEntryExists(dest, legacyImportMarker); exists || err != nil {
		return err
	}

	old, err := openImportDir(parent, former)
	if err != nil {
		return err
	}
	if old != nil {
		defer old.Close()
		oldInfo, err := old.Stat(".")
		if err != nil {
			return err
		}
		destInfo, err := dest.Stat(".")
		if err != nil || os.SameFile(oldInfo, destInfo) {
			return err
		}
		if err := importLegacyFiles(old, dest); err != nil {
			return err
		}
	}
	// Even an empty first launch records the decision, so data appearing under
	// the former name later is never picked up by this install.
	marker, err := dest.OpenFile(legacyImportMarker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return marker.Close()
}

// openImportDir skips links and non-directories. A rooted open keeps a path
// replaced between the check and the open from escaping its data root.
func openImportDir(root *os.Root, name string) (*os.Root, error) {
	before, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !before.IsDir() {
		return nil, err
	}
	dir, err := root.OpenRoot(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	after, err := dir.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

func importEntryExists(root *os.Root, name string) (bool, error) {
	_, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func importLegacyFiles(old, dest *os.Root) error {
	for _, name := range [...]string{"settings.json", "session.json", "lyric_choices.json", "lyric-offsets.json"} {
		if err := importLegacyFile(old, dest, name); err != nil {
			return err
		}
	}

	var destLocal *os.Root
	if exists, err := importEntryExists(dest, "local"); err != nil {
		return err
	} else if exists {
		destLocal, err = openImportDir(dest, "local")
		if err != nil || destLocal == nil {
			return err
		}
		defer destLocal.Close()
		if exists, err := importEntryExists(destLocal, "library.json"); exists || err != nil {
			return err
		}
	}
	oldLocal, err := openImportDir(old, "local")
	if err != nil || oldLocal == nil {
		return err
	}
	defer oldLocal.Close()
	library, err := readLegacyFile(oldLocal, "library.json")
	if err != nil || library == nil {
		return err
	}
	library = legacyPayload("library.json", library)
	if library == nil {
		return nil
	}
	if destLocal == nil {
		if err := dest.Mkdir("local", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		destLocal, err = openImportDir(dest, "local")
		if err != nil || destLocal == nil {
			return err
		}
		defer destLocal.Close()
	}
	return publishLegacyFile(destLocal, "library.json", library)
}

func importLegacyFile(old, dest *os.Root, name string) error {
	if exists, err := importEntryExists(dest, name); exists || err != nil {
		return err
	}
	data, err := readLegacyFile(old, name)
	if err != nil || data == nil {
		return err
	}
	if data := legacyPayload(name, data); data != nil {
		return publishLegacyFile(dest, name, data)
	}
	return nil
}

func readLegacyFile(root *os.Root, name string) ([]byte, error) {
	before, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !before.Mode().IsRegular() {
		return nil, err
	}
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) {
		return nil, err
	}
	return io.ReadAll(file)
}

// A private temporary file is published atomically only if the final name is
// free. Earlier copies survive a failure, and a retry cannot replace them.
func publishLegacyFile(root *os.Root, name string, data []byte) error {
	temp := ".legacy-import-" + rand.Text()
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := root.Link(temp, name); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

// Malformed legacy state is skipped. Only filesystem failures warrant a retry.
func legacyPayload(name string, data []byte) []byte {
	if trimmed := bytes.TrimSpace(data); len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}
	switch name {
	case "settings.json":
		s := defaultSettings()
		s.Agents = false // older settings may predate agent access
		if json.Unmarshal(data, &s) != nil {
			return nil
		}
		s.PluginsChecked = time.Time{}
		s.PluginUpdates = nil
		data, _ = json.Marshal(s)
	case "session.json":
		var s player.Session
		if json.Unmarshal(data, &s) != nil || sessionCurrent(s) == nil {
			return nil
		}
		for i := range s.Queue {
			t := &s.Queue[i]
			if _, localFile := music.PathOf(t.Album.ImageURL); localFile {
				t.Album.ImageURL = ""
			}
		}
		data, _ = json.Marshal(s)
	case "library.json":
		data, _ = local.SanitizeLibraryJSON(data)
	case "lyric_choices.json":
		var choices map[string]source.Result
		if json.Unmarshal(data, &choices) != nil {
			return nil
		}
		data, _ = json.Marshal(choices)
	case "lyric-offsets.json":
		var offsets map[string]int64
		if json.Unmarshal(data, &offsets) != nil {
			return nil
		}
		limit := player.MaxLyricOffset.Milliseconds()
		for _, ms := range offsets {
			if ms < -limit || ms > limit {
				return nil
			}
		}
	default:
		return nil
	}
	return data
}
