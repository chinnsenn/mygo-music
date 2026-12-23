// [INPUT]: Saved sessions, local scan notifications and new playback choices.
// [OUTPUT]: Coverage of playback persistence and paused startup restore.
// [POS]: App playback-session tests.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"mygo-music/internal/local"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// The session is kept a while after playback changes and every while as
// it plays, and paused nothing more is due. It was kept by a ticker that
// woke the app, and redrew its window, every half minute even at rest.
func TestSessionRestsWhilePaused(t *testing.T) {
	var due []func()
	defer func(after func(time.Duration, func())) { sessionAfter = after }(sessionAfter)
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }

	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue([]music.Track{song("7", "宝船")})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	a.pl.TogglePlay()
	a.pl.TogglePlay()
	if len(due) != 1 {
		t.Fatalf("%d saves due after pausing and playing", len(due))
	}
	due[0]()
	if len(due) != 2 {
		t.Fatalf("playing, %d saves due after one, want another", len(due)-1)
	}

	a.pl.TogglePlay()
	due[1]()
	if len(due) != 2 {
		t.Errorf("paused, %d more saves due", len(due)-2)
	}
}

// keptSession keeps a session as the app would have on quitting, and takes it
// away with the test.
func keptSession(t *testing.T, s player.Session) {
	t.Helper()
	path, err := sessionPath()
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })
}

// Started again, the app picks up the station it played, paused where it was,
// and the station's source goes on feeding it.
func TestRestoreSessionReattachesRadio(t *testing.T) {
	asked := make(chan string, 4)
	a := newTestApp()
	ch := posts(a)
	fake(a).stationNext = func(id string) ([]music.Track, error) {
		asked <- id
		tr := song("3", "三")
		tr.Source = "fake"
		return []music.Track{tr}, nil
	}
	name := radioName("fake", &music.Station{ID: "st", Name: "Night Drive"})
	tr := song("1", "一")
	tr.Source = "fake"
	keptSession(t, player.Session{Queue: []music.Track{tr}, Order: []int{0}, At: 0, Position: 5000, Radio: name})

	a.restoreSession(false)
	if a.pl.Radio() != name || a.pl.Playing() {
		t.Fatalf("radio %q, playing %v", a.pl.Radio(), a.pl.Playing())
	}
	if id := wait(t, asked, "the station's next songs"); id != "st" {
		t.Fatalf("asked station %q", id)
	}
	until(t, ch, func() bool { return len(a.pl.Queue()) == 2 })
	if radioLabel(a.pl.Radio()) != "Night Drive" {
		t.Errorf("the radio is called %q", radioLabel(a.pl.Radio()))
	}
}

// A session whose radio's source went away picks up its songs without a crash,
// the radio adding nothing more.
func TestRestoreSessionOfGoneSource(t *testing.T) {
	a := newTestApp()
	tr := song("1", "一")
	tr.Source = "gone"
	keptSession(t, player.Session{Queue: []music.Track{tr}, Order: []int{0}, At: 0, Radio: radioName("gone", &music.Station{ID: "st", Name: "Night Drive"})})

	a.restoreSession(false)
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" || len(a.pl.Queue()) != 1 {
		t.Errorf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
}

// A cold scan resumes a saved local track at its position unless the listener selects a different queue, and plugin sessions start without waiting.
func TestRestoreSessionWithColdLocalCatalog(t *testing.T) {
	folder := t.TempDir()
	fixture := readLegacyFixture(t, filepath.Join("..", "player", "testdata", "seek.flac"))
	writeLegacyFixture(t, filepath.Join(folder, "resume.flac"), string(fixture))
	seed := local.New(t.TempDir())
	scanned := make(chan struct{}, 1)
	seed.OnChange(func() {
		if !seed.Scanning() {
			select {
			case scanned <- struct{}{}:
			default:
			}
		}
	})
	seed.AddFolders(folder)
	wait(t, scanned, "the former catalog's scan")
	found, err := seed.Search("", music.SearchTracks, 0)
	if err != nil || len(found.Tracks) != 1 {
		t.Fatalf("scan found %+v: %v", found, err)
	}
	track := found.Tracks[0]
	legacyLibrary, err := json.Marshal(map[string][]string{"folders": {folder}})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"restore local song", "new queue wins", "plugin restores immediately"} {
		t.Run(name, func(t *testing.T) {
			data := useLegacyTestRoot(t, t.TempDir(), "Versebay")
			writeLegacyFixture(t, filepath.Join(data, "local", "library.json"), string(legacyLibrary))
			a := newTestApp()
			ch := posts(a)
			a.pl = player.New(a.post)
			a.pl.Source = a.sourceByID
			a.local = local.New(filepath.Join(data, "local"))
			lib := addFake(a, a.local)
			a.local.OnChange(func() { a.post(func() { a.libraryChanged(lib) }) })

			selected := music.Track{ID: "picked", Source: "fake", Name: "Listener's pick"}
			saved := track
			if name == "plugin restores immediately" {
				saved = selected
			}
			keptSession(t, player.Session{
				Queue: []music.Track{saved}, Order: []int{0}, Position: 500,
			})
			a.boot()
			if name == "plugin restores immediately" {
				if cur := a.pl.Current(); cur == nil || cur.ID != saved.ID {
					t.Errorf("plugin track did not restore immediately: %+v", cur)
				}
				until(t, ch, func() bool { return !a.local.Scanning() })
				return
			}
			if cur := a.pl.Current(); cur != nil {
				t.Fatalf("track was loaded before the scan completed: %+v", cur)
			}
			if name == "new queue wins" {
				a.pl.PlayQueue([]music.Track{selected}, 0)
			}
			until(t, ch, func() bool { return a.restored })
			if name == "new queue wins" {
				if cur := a.pl.Current(); cur == nil || cur.ID != selected.ID {
					t.Errorf("scan replaced the listener's selection: %+v", cur)
				}
				return
			}
			until(t, ch, func() bool { return !a.pl.Loading() })
			if cur := a.pl.Current(); cur == nil || cur.ID != saved.ID || !a.pl.Ready() ||
				a.pl.Playing() || a.pl.Position() != 500*time.Millisecond {
				t.Errorf("restored track %+v, playing %v at %v, player error %q", cur, a.pl.Playing(), a.pl.Position(), a.pl.Err())
			}
		})
	}
}
