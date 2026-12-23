// [INPUT]: Saved lyric offsets, player restarts, write failures and corrupt local files.
// [OUTPUT]: Deterministic checks of per-version persistence and failure rollback.
// [POS]: The app's lyric timing storage tests, independent of the timing controls.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

func storedOffsetPlayer(store *lyricOffsetStore, tr music.Track, lines []lyrics.Line) *player.Player {
	p := &player.Player{}
	if store != nil {
		p.SetLyricOffsetStore(store)
	}
	p.Cue([]music.Track{tr})
	p.SetLyrics(lines)
	return p
}

// A restart restores each track and lyric version's exact millisecond offset, and zero clears only one.
func TestLyricOffsetStoreRestartAndIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timing.json")
	store := newLyricOffsetStore(path)
	first := lyrics.Build("[00:01.00]first", "")
	second := lyrics.Build("[00:02.00]second", "")
	tr := music.Track{Source: "one", ID: "same"}
	p := storedOffsetPlayer(store, tr, first)
	firstKey := p.LyricOffsetKey()
	if err := p.SetLyricOffset(firstKey, 137*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	p.SetLyrics(second)
	secondKey := p.LyricOffsetKey()
	if err := p.SetLyricOffset(secondKey, -1234*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	other := tr
	other.Source = "two"
	p.Cue([]music.Track{other})
	p.SetLyrics(first)
	otherKey := p.LyricOffsetKey()
	if err := p.SetLyricOffset(otherKey, player.MaxLyricOffset); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ms map[string]int64
	if err := json.Unmarshal(b, &ms); err != nil {
		t.Fatal(err)
	}
	if ms[firstKey] != 137 || ms[secondKey] != -1234 || ms[otherKey] != 10000 {
		t.Fatalf("file did not keep signed milliseconds: %+v", ms)
	}
	restarted := storedOffsetPlayer(newLyricOffsetStore(path), tr, first)
	if restarted.LyricOffsetKey() != firstKey || restarted.LyricOffset() != 137*time.Millisecond {
		t.Fatal("restart did not restore the first version")
	}
	restarted.SetLyrics(second)
	if restarted.LyricOffsetKey() != secondKey || restarted.LyricOffset() != -1234*time.Millisecond {
		t.Fatal("restart did not restore the second version")
	}
	if err := restarted.SetLyricOffset(secondKey, 0); err != nil {
		t.Fatal(err)
	}
	reloaded := newLyricOffsetStore(path)
	if d, ok := reloaded.Get(secondKey); ok || d != 0 {
		t.Fatal("reset version reappeared after restart")
	}
	if d, ok := reloaded.Get(firstKey); !ok || d != 137*time.Millisecond {
		t.Fatal("reset removed another lyric version")
	}
	if d, ok := reloaded.Get(otherKey); !ok || d != player.MaxLyricOffset {
		t.Fatal("reset removed another source's equal track ID")
	}
}

// A blocked atomic save preserves the file and saved memory, and rolls a live player preview back.
func TestLyricOffsetStoreSaveFailureRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timing.json")
	store := newLyricOffsetStore(path)
	lines := lyrics.Build("[00:01.00]line", "")
	p := storedOffsetPlayer(store, music.Track{Source: "local", ID: "song"}, lines)
	key := p.LyricOffsetKey()
	if err := p.SetLyricOffset(key, -137*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".part", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.PreviewLyricOffset(key, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := p.SetLyricOffset(key, time.Second); err == nil {
		t.Fatal("blocked write succeeded")
	}
	if p.LyricOffset() != -137*time.Millisecond {
		t.Fatal("failed save left the live preview applied")
	}
	if d, ok := store.Get(key); !ok || d != -137*time.Millisecond {
		t.Fatal("failed save changed stored memory")
	}
	if err := store.Set("new-version", time.Second); err == nil {
		t.Fatal("new failed write succeeded")
	}
	if _, ok := store.Get("new-version"); ok {
		t.Fatal("new failed write retained an offset")
	}
	if err := p.PreviewLyricOffset(key, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.SetLyricOffset(key, 0); err == nil || p.LyricOffset() != -137*time.Millisecond {
		t.Fatal("failed reset lost the saved adjustment")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("failed save replaced the original file")
	}
	if err := os.Remove(path + ".part"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetLyricOffset(key, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := newLyricOffsetStore(path).Get(key); ok {
		t.Fatal("successful reset did not persist")
	}
}

// A failed rename removes its temporary file and does not publish an unsaved adjustment.
func TestLyricOffsetStoreRenameFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	s := newLyricOffsetStore(filepath.Join(t.TempDir(), "missing.json"))
	s.path = path
	if err := s.Set("version", time.Second); err == nil {
		t.Fatal("renamed a file over a directory")
	}
	if _, ok := s.Get("version"); ok {
		t.Fatal("failed rename published an adjustment")
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatalf("failed rename left a temporary file: %v", err)
	}
}

// Corrupt or out-of-range data cannot be applied or overwritten, even after a live preview.
func TestLyricOffsetStoreCorruption(t *testing.T) {
	lines := lyrics.Build("[00:01.00]line", "")
	tr := music.Track{Source: "local", ID: "song"}
	key := storedOffsetPlayer(nil, tr, lines).LyricOffsetKey()
	for _, raw := range []string{
		"broken",
		`{"` + key + `":123,"broken":"not a number"}`,
		`{"` + key + `":10001}`,
		`{"` + key + `":-10001}`,
		`{"` + key + `":9223372036854775807}`,
	} {
		t.Run(raw, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "timing.json")
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			store := newLyricOffsetStore(path)
			if d, ok := store.Get(key); ok || d != 0 {
				t.Fatal("corrupt file exposed an adjustment")
			}
			p := storedOffsetPlayer(store, tr, lines)
			if p.LyricOffset() != 0 {
				t.Fatal("corrupt file adjusted lyrics")
			}
			if err := p.PreviewLyricOffset(key, time.Second); err != nil {
				t.Fatal(err)
			}
			if err := p.SetLyricOffset(key, time.Second); err == nil || p.LyricOffset() != 0 {
				t.Fatal("corrupt file was overwritten or preview was not rolled back")
			}
			if err := p.SetLyricOffset(key, 0); err == nil {
				t.Fatal("reset overwrote a corrupt file")
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != raw {
				t.Fatal("corrupt file changed")
			}
		})
	}
}

// Preview and lyric reads stay in memory and do not save until a timing change is committed.
func TestLyricOffsetStorePreviewDoesNotWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timing.json")
	store := newLyricOffsetStore(path)
	p := storedOffsetPlayer(store, music.Track{ID: "song"}, lyrics.Build("[00:01.00]line", ""))
	key := p.LyricOffsetKey()
	if err := p.SetLyricOffset(key, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.PreviewLyricOffset(key, -987*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		p.Lyrics()
		p.LyricOffsetKey()
		p.LyricOffset()
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("preview wrote a file: %v", err)
	}
	if d, ok := store.Get(key); ok || d != 0 {
		t.Fatal("preview changed saved memory")
	}
	p.SetLyrics(lyrics.Build("[00:01.00]line", ""))
	if p.LyricOffset() != 0 {
		t.Fatal("unsaved preview survived lyric reload")
	}
}
