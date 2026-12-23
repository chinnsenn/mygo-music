// [INPUT]: Temporary former and current app roots containing persisted state.
// [OUTPUT]: Coverage of migration, channel isolation, exclusions and retries.
// [POS]: Startup import tests using the same stores as the app.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"mygo-music/internal/local"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

func useLegacyTestRoot(t *testing.T, base, name string) string {
	t.Helper()
	previousPath, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatal(err)
	}
	previousName := mygo.App.Name()
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	mygo.App.SetName(name)
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() {
		mygo.App.SetPath(mygo.PathUserData, previousPath)
		mygo.App.SetName(previousName)
	})
	return dir
}

func writeLegacyFixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readLegacyFixture(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func assertLegacyAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s should be absent: %v", path, err)
	}
}

// The first launch imports listener state with stable source keys and a restart leaves deleted state deleted.
func TestLegacyDataImportsListenerStateOnce(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, "MyGo Music")
	dest := useLegacyTestRoot(t, base, "Versebay")
	fixtures := map[string]string{
		"settings.json": `{"appearance":"dark","volume":0.4,"source":"youtube-music","disabledPlugins":["youtube-music"],` +
			`"lyricFallback":true,"lyricConfig":{"sources":["qq","",""],"token":"private-token"},` +
			`"pluginsChecked":"2026-12-01T00:00:00Z","pluginUpdates":{"youtube-music":"3"},"updateDownloads":true}`,
		"local/library.json": `{"folders":["my-music"],"likes":["track"],"playlists":[{"id":"mix","name":"My Mix","tracks":["track"]}],"recent":["track"]}`,
		"session.json": `{"queue":[{"id":"video","source":"youtube-music","name":"Video"},` +
			`{"id":"track","source":"local","name":"Local","album":{"imageUrl":"file:///old/covers/art"}}],` +
			`"order":[1,0],"at":1,"shuffle":true,"position":1500}`,
		"lyric_choices.json": `{"13:youtube-musicvideo":{"LRC":"[00:01.00] Words","Source":"QQ"}}`,
		"lyric-offsets.json": `{"local-version":350,"remote-version":-200}`,
	}
	for name, data := range fixtures {
		writeLegacyFixture(t, filepath.Join(old, name), data)
	}
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	s := loadSettings()
	if s.Appearance != "dark" || s.Volume != 0.4 || s.Source != "youtube-music" ||
		!slices.Equal(s.DisabledPlugins, []string{"youtube-music"}) || !s.LyricFallback || s.LyricConfig.Sources[0] != "qq" {
		t.Errorf("loaded settings: %+v", s)
	}
	if !s.PluginsChecked.IsZero() || len(s.PluginUpdates) != 0 ||
		strings.Contains(string(readLegacyFixture(t, filepath.Join(dest, "settings.json"))), "private-token") {
		t.Error("old updater or credential state survived in settings")
	}

	library := local.New(filepath.Join(dest, "local"))
	liked, err := library.IsLiked([]string{"track"})
	if err != nil || !liked["track"] || !slices.Equal(library.Folders(), []string{"my-music"}) {
		t.Errorf("local library: folders %v, likes %v, error %v", library.Folders(), liked, err)
	}
	list, err := library.Playlist("mix")
	if err != nil || list.Name != "My Mix" {
		t.Errorf("local playlist: %v, %v", list, err)
	}

	var session player.Session
	if err := json.Unmarshal(readLegacyFixture(t, filepath.Join(dest, "session.json")), &session); err != nil {
		t.Fatal(err)
	}
	if len(session.Queue) != 2 || !slices.Equal(session.Order, []int{1, 0}) || session.At != 1 ||
		!session.Shuffle || session.Position != 1500 || session.Queue[0].Source != "youtube-music" ||
		session.Queue[1].Source != local.ID || session.Queue[1].Album.ImageURL != "" {
		t.Errorf("loaded session: %+v", session)
	}

	choices := newLyricChoicesStore(filepath.Join(dest, "lyric_choices.json"))
	for _, id := range []string{"youtube-music", "ytm-go"} {
		key := player.TrackKey(&music.Track{Source: id, ID: "video"})
		choice, ok := choices.Get(key)
		if id == "youtube-music" && (!ok || choice.LRC != "[00:01.00] Words") || id == "ytm-go" && ok {
			t.Errorf("choice for %s: %+v, %v", id, choice, ok)
		}
	}
	offsets := newLyricOffsetStore(filepath.Join(dest, "lyric-offsets.json"))
	if ms, ok := offsets.Get("remote-version"); !ok || ms != -200*time.Millisecond {
		t.Errorf("imported offset: %v, %v", ms, ok)
	}

	assertLegacyAbsent(t, filepath.Join(old, legacyImportMarker))
	for name, want := range fixtures {
		path := filepath.Join(old, name)
		if got := string(readLegacyFixture(t, path)); got != want {
			t.Errorf("former file %s was changed", name)
		}
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{"settings.json", "session.json", "local/library.json", legacyImportMarker} {
			info, err := os.Stat(filepath.Join(dest, name))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s is not private: %v, %v", name, info, err)
			}
		}
	}

	deleted := filepath.Join(dest, "lyric_choices.json")
	if err := os.Remove(deleted); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	assertLegacyAbsent(t, deleted)
}

// Launching without a former release completes the import, while development state stays in the development channel.
func TestLegacyDataIsolatesChannelsAndRemembersEmptyLaunch(t *testing.T) {
	base := t.TempDir()
	prod := useLegacyTestRoot(t, base, "Versebay")
	oldDev := filepath.Join(base, "MyGo Music Dev", "settings.json")
	writeLegacyFixture(t, oldDev, `{"volume":0.2}`)
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	assertLegacyAbsent(t, filepath.Join(prod, "settings.json"))
	writeLegacyFixture(t, filepath.Join(base, "MyGo Music", "settings.json"), `{"volume":0.9}`)
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	assertLegacyAbsent(t, filepath.Join(prod, "settings.json"))

	useLegacyTestRoot(t, base, "Versebay Dev")
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	if s := loadSettings(); s.Volume != 0.2 {
		t.Errorf("development release volume %v, want 0.2", s.Volume)
	}
}

// Importing settings keeps an explicit denial of agent access in force.
func TestLegacyDataPreservesDisabledAgentAccess(t *testing.T) {
	base := t.TempDir()
	useLegacyTestRoot(t, base, "Versebay")
	writeLegacyFixture(t, filepath.Join(base, "MyGo Music", "settings.json"), `{"agents":false,"appearance":"dark"}`)
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	if s := loadSettings(); s.Agents || s.Appearance != "dark" {
		t.Errorf("imported appearance %q and agent access %v", s.Appearance, s.Agents)
	}
}

// Valid neighboring state imports even when legacy files are corrupt or excluded and the destination already has preferences.
func TestLegacyDataSkipsBadAndExcludedFiles(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, "MyGo Music")
	dest := useLegacyTestRoot(t, base, "Versebay")
	writeLegacyFixture(t, filepath.Join(dest, "settings.json"), `{"appearance":"light"}`)
	writeLegacyFixture(t, filepath.Join(old, "settings.json"), `{"appearance":"dark"}`)
	writeLegacyFixture(t, filepath.Join(old, "session.json"), `{"queue":[`)
	writeLegacyFixture(t, filepath.Join(old, "lyric-offsets.json"), `{"version":10001}`)
	writeLegacyFixture(t, filepath.Join(old, "lyric_choices.json"), `{"track":{"LRC":"[00:01.00] Words"}}`)
	for _, name := range []string{
		"local/index.json", "local/covers/art", "settings.json.part", "plugin-data/youtube-music/account.json",
		"plugins/youtube-music.so", "grants.json", "agents.json", "updater.json", "cache/track", "unknown.json",
	} {
		writeLegacyFixture(t, filepath.Join(old, name), `{}`)
	}
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	if s := loadSettings(); s.Appearance != "light" {
		t.Errorf("existing settings were overwritten: %s", s.Appearance)
	}
	if choices := newLyricChoicesStore(filepath.Join(dest, "lyric_choices.json")); choices.loadErr != nil {
		t.Fatal(choices.loadErr)
	} else if _, ok := choices.Get("track"); !ok {
		t.Error("valid choices were skipped along with corrupt files")
	}
	for _, name := range []string{"local", "session.json", "lyric-offsets.json", "settings.json.part", "plugins", "plugin-data",
		"grants.json", "agents.json", "updater.json", "cache", "unknown.json"} {
		assertLegacyAbsent(t, filepath.Join(dest, name))
	}
}

// Importing skips linked paths in both roots and leaves their targets untouched.
func TestLegacyDataSkipsLinks(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, "MyGo Music")
	dest := useLegacyTestRoot(t, base, "Versebay")
	outside := t.TempDir()
	settings := filepath.Join(outside, "settings.json")
	writeLegacyFixture(t, settings, `{"appearance":"dark"}`)
	writeLegacyFixture(t, filepath.Join(old, "local", "library.json"), `{"likes":["local-track"]}`)
	writeLegacyFixture(t, filepath.Join(old, "lyric_choices.json"), `{"track":{"LRC":"[00:01.00] Words"}}`)
	for _, link := range [][2]string{
		{settings, filepath.Join(old, "settings.json")},
		{outside, filepath.Join(dest, "local")},
		{filepath.Join(outside, "missing"), filepath.Join(dest, "lyric_choices.json")},
	} {
		if err := os.Symlink(link[0], link[1]); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlinks unavailable: %v", err)
			}
			t.Fatal(err)
		}
	}
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	assertLegacyAbsent(t, filepath.Join(dest, "settings.json"))
	assertLegacyAbsent(t, filepath.Join(outside, "library.json"))
	assertLegacyAbsent(t, filepath.Join(outside, "missing"))
	if got, err := os.Readlink(filepath.Join(dest, "lyric_choices.json")); err != nil || got != filepath.Join(outside, "missing") {
		t.Errorf("destination symlink was replaced: %q, %v", got, err)
	}
	if got := string(readLegacyFixture(t, settings)); got != `{"appearance":"dark"}` {
		t.Errorf("symlink target was changed: %q", got)
	}
}

// An unreadable file leaves the import retryable without replacing state already copied and changed in Versebay.
func TestLegacyDataRetriesOperationalFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires enforced Unix file-mode permissions")
	}
	base := t.TempDir()
	old := filepath.Join(base, "MyGo Music")
	dest := useLegacyTestRoot(t, base, "Versebay")
	writeLegacyFixture(t, filepath.Join(old, "settings.json"), `{"appearance":"dark"}`)
	legacyOffsets := filepath.Join(old, "lyric-offsets.json")
	writeLegacyFixture(t, legacyOffsets, `{"version":250}`)
	if err := os.Chmod(legacyOffsets, 0); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyData(); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("missing permission error: %v", err)
	}
	assertLegacyAbsent(t, filepath.Join(dest, legacyImportMarker))
	if s := loadSettings(); s.Appearance != "dark" {
		t.Fatalf("valid settings before failure: %q", s.Appearance)
	}
	writeLegacyFixture(t, filepath.Join(dest, "settings.json"), `{"appearance":"light"}`)
	if err := os.Chmod(legacyOffsets, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyData(); err != nil {
		t.Fatal(err)
	}
	if s := loadSettings(); s.Appearance != "light" {
		t.Errorf("retry overwrote current settings: %q", s.Appearance)
	}
	offsets := newLyricOffsetStore(filepath.Join(dest, "lyric-offsets.json"))
	if offset, ok := offsets.Get("version"); !ok || offset != 250*time.Millisecond {
		t.Errorf("retried offset: %v, %v", offset, ok)
	}
	readLegacyFixture(t, filepath.Join(dest, legacyImportMarker))
}
