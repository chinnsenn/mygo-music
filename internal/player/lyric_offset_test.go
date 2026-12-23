// [INPUT]: Timed lyric versions, track changes, previews and persistence failures.
// [OUTPUT]: Deterministic checks of shared lyric timing and playback isolation.
// [POS]: The player's lyric timing behavior tests, including automatic and manual loading.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package player

import (
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/lyrics/source"
	"mygo-music/internal/music"
)

type offsetTestStore struct {
	data   map[string]time.Duration
	err    error
	reads  int
	writes int
}

func (s *offsetTestStore) Get(key string) (time.Duration, bool) {
	s.reads++
	d, ok := s.data[key]
	return d, ok
}

func (s *offsetTestStore) Set(key string, d time.Duration) error {
	s.writes++
	if s.err != nil {
		return s.err
	}
	s.data[key] = d
	return nil
}

func (s *offsetTestStore) Delete(key string) error {
	s.writes++
	if s.err != nil {
		return s.err
	}
	delete(s.data, key)
	return nil
}

func offsetLines() []lyrics.Line {
	return []lyrics.Line{{
		At: 100 * time.Millisecond, End: 2 * time.Second,
		Text: "the line", Translation: "translated",
		Words: []lyrics.Word{{Text: "the ", Start: 100 * time.Millisecond, End: time.Second}, {Text: "line", Start: time.Second, End: 2 * time.Second}},
	}}
}

func requireOffset(t *testing.T, p *Player, original []lyrics.Line, offset time.Duration) {
	t.Helper()
	lines, loaded := p.Lyrics()
	if !loaded || p.LyricOffset() != offset || len(lines) != len(original) {
		t.Fatalf("offset %v, loaded %v, lines %+v", p.LyricOffset(), loaded, lines)
	}
	for i, line := range original {
		got := lines[i]
		if got.At != line.At+offset || got.End != line.End+offset || got.Text != line.Text || got.Translation != line.Translation || len(got.Words) != len(line.Words) {
			t.Fatalf("line %d: %+v, original %+v, offset %v", i, got, line, offset)
		}
		for j, word := range line.Words {
			got := got.Words[j]
			if got.Start != word.Start+offset || got.End != word.End+offset || got.Text != word.Text {
				t.Fatalf("word %d/%d: %+v, original %+v, offset %v", i, j, got, word, offset)
			}
		}
	}
}

// Signed offsets shift every line and word without clamping, mutating snapshots or moving audio.
func TestLyricOffsetSignedImmutable(t *testing.T) {
	p := &Player{}
	tr := track()
	p.Cue([]music.Track{tr})
	original := offsetLines()
	p.SetLyrics(original)
	p.Hold(42 * time.Second)
	key, rev, duration := p.LyricOffsetKey(), p.SeekRev(), p.Duration()
	notices := 0
	p.OnState = func() { notices++ }
	if err := p.PreviewLyricOffset(key, 137*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	requireOffset(t, p, original, 137*time.Millisecond)
	later, _ := p.Lyrics()
	snapshot := offsetLines()
	snapshot[0].At += 137 * time.Millisecond
	snapshot[0].End += 137 * time.Millisecond
	for i := range snapshot[0].Words {
		snapshot[0].Words[i].Start += 137 * time.Millisecond
		snapshot[0].Words[i].End += 137 * time.Millisecond
	}
	if err := p.PreviewLyricOffset(key, -1234*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	requireOffset(t, p, original, -1234*time.Millisecond)
	if !reflect.DeepEqual(original, offsetLines()) || !reflect.DeepEqual(later, snapshot) {
		t.Fatal("timing edit mutated an older lyric slice")
	}
	if err := p.PreviewLyricOffset(key, -1234*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if notices != 2 {
		t.Fatalf("unchanged preview notified: %d", notices)
	}
	if err := p.SetLyricOffset(key, 0); err != nil {
		t.Fatal(err)
	}
	requireOffset(t, p, original, 0)
	reset, _ := p.Lyrics()
	if &reset[0] != &original[0] || &reset[0].Words[0] != &original[0].Words[0] || notices != 3 {
		t.Fatal("zero did not reuse originals or notify")
	}
	if p.LyricOffsetKey() != key || p.Position() != 42*time.Second || p.SeekRev() != rev || p.Duration() != duration || !p.Playing() || len(p.Queue()) != 1 || p.Current().ID != tr.ID {
		t.Fatal("timing adjustment changed playback or version identity")
	}
}

// Lines with and without words shift correctly when all word slices share one backing array.
func TestLyricOffsetWordSlicesAcrossLines(t *testing.T) {
	p := &Player{}
	p.Cue([]music.Track{track()})
	last := offsetLines()[0]
	last.At += 5 * time.Second
	last.End += 5 * time.Second
	for i := range last.Words {
		last.Words[i].Start += 5 * time.Second
		last.Words[i].End += 5 * time.Second
	}
	original := append(offsetLines(), lyrics.Line{At: 3 * time.Second, End: 4 * time.Second, Text: "interlude"}, last)
	p.SetLyrics(original)
	for _, offset := range []time.Duration{137 * time.Millisecond, -1234 * time.Millisecond} {
		if err := p.PreviewLyricOffset(p.LyricOffsetKey(), offset); err != nil {
			t.Fatal(err)
		}
		requireOffset(t, p, original, offset)
	}
}

// Bounds and stale keys reject edits without disturbing the current version's preview.
func TestLyricOffsetBoundsAndStale(t *testing.T) {
	p := &Player{}
	if p.LyricOffsetKey() != "" || p.PreviewLyricOffset("", time.Second) == nil {
		t.Fatal("accepted timing without lyrics")
	}
	tr := track()
	p.Cue([]music.Track{tr})
	p.SetLyrics(offsetLines())
	key := p.LyricOffsetKey()
	for _, offset := range []time.Duration{-MaxLyricOffset, MaxLyricOffset} {
		if err := p.SetLyricOffset(key, offset); err != nil {
			t.Fatal(err)
		}
		requireOffset(t, p, offsetLines(), offset)
	}
	for _, offset := range []time.Duration{-MaxLyricOffset - time.Nanosecond, MaxLyricOffset + time.Nanosecond} {
		if !errors.Is(p.PreviewLyricOffset(key, offset), ErrLyricOffsetRange) || !errors.Is(p.SetLyricOffset(key, offset), ErrLyricOffsetRange) || p.LyricOffset() != MaxLyricOffset {
			t.Fatal("out-of-range edit changed timing")
		}
	}
	other := tr
	other.ID = "next"
	p.Cue([]music.Track{other})
	if p.LyricOffsetKey() != "" || p.SetLyricOffset(key, time.Second) == nil {
		t.Fatal("cue retained the previous timing target")
	}
	p.SetLyrics(offsetLines())
	if err := p.PreviewLyricOffset(p.LyricOffsetKey(), -time.Second); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(p.SetLyricOffset(key, 0), ErrStaleLyrics) || p.LyricOffset() != -time.Second {
		t.Fatal("stale save disturbed the new preview")
	}
	other.ShowID = "podcast"
	p.Cue([]music.Track{other})
	p.SetLyrics(offsetLines())
	if p.LyricOffsetKey() != "" || p.LyricOffset() != 0 || p.SetLyricOffset(key, 0) == nil {
		t.Fatal("podcast captions accepted a timing adjustment")
	}
	p.SetLyrics(nil)
	if p.LyricOffsetKey() != "" {
		t.Fatal("empty lyrics retained a timing target")
	}
}

// Saved timing follows only its track and lyric version, while previews disappear on reload.
func TestLyricOffsetVersionsAndTracks(t *testing.T) {
	p := &Player{}
	tr := music.Track{Source: "one", ID: "same"}
	p.Cue([]music.Track{tr})
	first, second := offsetLines(), offsetLines()
	second[0].At += time.Millisecond
	p.SetLyrics(first)
	firstKey := p.LyricOffsetKey()
	if err := p.SetLyricOffset(firstKey, 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := p.PreviewLyricOffset(firstKey, -time.Second); err != nil {
		t.Fatal(err)
	}
	p.SetLyrics(first)
	requireOffset(t, p, first, 250*time.Millisecond)
	p.SetLyrics(second)
	secondKey := p.LyricOffsetKey()
	requireOffset(t, p, second, 0)
	if err := p.SetLyricOffset(secondKey, -333*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	p.SetLyrics(first)
	requireOffset(t, p, first, 250*time.Millisecond)
	if err := p.SetLyricOffset(firstKey, 0); err != nil {
		t.Fatal(err)
	}
	p.SetLyrics(second)
	requireOffset(t, p, second, -333*time.Millisecond)
	other := tr
	other.Source = "two"
	p.Cue([]music.Track{other})
	p.SetLyrics(second)
	requireOffset(t, p, second, 0)
	if err := p.SetLyricOffset(p.LyricOffsetKey(), -777*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	p.Cue([]music.Track{tr})
	p.SetLyrics(first)
	requireOffset(t, p, first, 0)
	p.SetLyrics(second)
	requireOffset(t, p, second, -333*time.Millisecond)
	if p.LyricOffsetKey() != secondKey {
		t.Fatal("returning to a lyric version changed its identity")
	}
}

// Changes to original text or line and word times never inherit another version's adjustment.
func TestLyricOffsetFingerprint(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func([]lyrics.Line)
	}{
		{"text", func(l []lyrics.Line) { l[0].Text += " changed" }},
		{"translation", func(l []lyrics.Line) { l[0].Translation += " changed" }},
		{"line start", func(l []lyrics.Line) { l[0].At += time.Millisecond }},
		{"line end", func(l []lyrics.Line) { l[0].End += time.Millisecond }},
		{"word text", func(l []lyrics.Line) { l[0].Words[0].Text += " changed" }},
		{"word start", func(l []lyrics.Line) { l[0].Words[0].Start += time.Millisecond }},
		{"word end", func(l []lyrics.Line) { l[0].Words[0].End += time.Millisecond }},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &Player{}
			p.Cue([]music.Track{track()})
			p.SetLyrics(offsetLines())
			key := p.LyricOffsetKey()
			if err := p.SetLyricOffset(key, time.Second); err != nil {
				t.Fatal(err)
			}
			changed := offsetLines()
			c.change(changed)
			p.SetLyrics(changed)
			if p.LyricOffsetKey() == key || p.LyricOffset() != 0 || !errors.Is(p.SetLyricOffset(key, 0), ErrStaleLyrics) {
				t.Fatal("another version inherited timing or accepted an old edit")
			}
			p.SetLyrics(offsetLines())
			requireOffset(t, p, offsetLines(), time.Second)
		})
	}
}

// Failed saves and resets roll live previews back to the saved offset, with no frame-time I/O.
func TestLyricOffsetSaveFailureRollsBack(t *testing.T) {
	p := &Player{}
	p.Cue([]music.Track{track()})
	store := &offsetTestStore{data: make(map[string]time.Duration)}
	p.SetLyricOffsetStore(store)
	p.SetLyrics(offsetLines())
	key := p.LyricOffsetKey()
	if err := p.SetLyricOffset(key, 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	reads, writes := store.reads, store.writes
	notices := 0
	p.OnState = func() { notices++ }
	if err := p.PreviewLyricOffset(key, time.Second); err != nil {
		t.Fatal(err)
	}
	lines, _ := p.Lyrics()
	for range 20 {
		got, _ := p.Lyrics()
		if &got[0] != &lines[0] || p.LyricOffsetKey() != key || p.LyricOffset() != time.Second {
			t.Fatal("reading lyrics rebuilt the adjusted view")
		}
	}
	if store.reads != reads || store.writes != writes {
		t.Fatal("preview or rendering touched persistence")
	}
	store.err = errors.New("disk full")
	if !errors.Is(p.SetLyricOffset(key, time.Second), store.err) {
		t.Fatal("save failure was hidden")
	}
	requireOffset(t, p, offsetLines(), 250*time.Millisecond)
	if notices != 2 || store.data[key] != 250*time.Millisecond {
		t.Fatal("failed preview save did not restore and notify")
	}
	if err := p.PreviewLyricOffset(key, 0); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(p.SetLyricOffset(key, 0), store.err) {
		t.Fatal("reset failure was hidden")
	}
	requireOffset(t, p, offsetLines(), 250*time.Millisecond)
	store.err = nil
	if err := p.SetLyricOffset(key, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.data[key]; ok {
		t.Fatal("zero retained a saved adjustment")
	}
}

// Recommitting saved timing does not write, and reverting a preview still restores the shared view.
func TestLyricOffsetUnchangedSave(t *testing.T) {
	p := &Player{}
	store := &offsetTestStore{data: make(map[string]time.Duration)}
	p.SetLyricOffsetStore(store)
	p.Cue([]music.Track{track()})
	p.SetLyrics(offsetLines())
	key := p.LyricOffsetKey()
	if err := p.SetLyricOffset(key, 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	writes := store.writes
	store.err = errors.New("disk unavailable")
	if err := p.SetLyricOffset(key, 250*time.Millisecond); err != nil || store.writes != writes {
		t.Fatal("unchanged timing attempted a save")
	}
	if err := p.PreviewLyricOffset(key, time.Second); err != nil {
		t.Fatal(err)
	}
	if err := p.SetLyricOffset(key, 250*time.Millisecond); err != nil || store.writes != writes {
		t.Fatal("reverting to saved timing attempted a save")
	}
	requireOffset(t, p, offsetLines(), 250*time.Millisecond)
}

// Automatic, manual and cross-source switching restore their own timing without changing playback.
func TestLyricOffsetAutomaticManualAndFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := lyricsPlayer()
		defer p.stop()
		tr := track()
		p.Cue([]music.Track{tr})
		p.Hold(42 * time.Second)
		src := &lyricSource{can: true, got: &music.Lyrics{LRC: "[00:01.00]source"}}
		p.Source = func(string) music.Source { return src }
		notices, notifiedKey := 0, ""
		p.OnState = func() { notices++; notifiedKey = p.LyricOffsetKey() }
		load := func() {
			t.Helper()
			before := notices
			p.loadLyrics(p.gen, src, tr)
			synctest.Wait()
			(<-ch)()
			if notices != before+1 || notifiedKey == "" || notifiedKey != p.LyricOffsetKey() {
				t.Fatal("automatic lyric completion did not notify its current timing target")
			}
		}
		load()
		sourceKey := p.LyricOffsetKey()
		if err := p.SetLyricOffset(sourceKey, 300*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		manual := source.Result{LRC: "[00:02.00]chosen"}
		if err := p.ApplyManualLyrics(&tr, manual); err != nil {
			t.Fatal(err)
		}
		manualKey := p.LyricOffsetKey()
		if p.LyricOffset() != 0 || manualKey == sourceKey {
			t.Fatal("manual lyrics inherited source timing")
		}
		if err := p.SetLyricOffset(manualKey, -700*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		p.SetLyricFallback(false)
		if p.LyricOffsetKey() != "" || p.SetLyricOffset(manualKey, 0) == nil {
			t.Fatal("disabled manual version retained an edit target")
		}
		synctest.Wait()
		(<-ch)()
		if p.LyricOffsetKey() != sourceKey || p.LyricOffset() != 300*time.Millisecond {
			t.Fatal("source timing did not return with cross-source off")
		}
		if err := p.SetLyricOffset(sourceKey, 400*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		p.SetLyricFallback(true)
		if p.LyricOffsetKey() != manualKey || p.LyricOffset() != -700*time.Millisecond {
			t.Fatal("manual timing did not return")
		}
		if err := p.ResetManualLyrics(&tr); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		(<-ch)()
		if p.LyricOffsetKey() != sourceKey || p.LyricOffset() != 400*time.Millisecond {
			t.Fatal("automatic reset did not restore source timing")
		}
		if err := p.ApplyManualLyrics(&tr, manual); err != nil {
			t.Fatal(err)
		}
		if p.LyricOffset() != -700*time.Millisecond || p.Position() != 42*time.Second || !p.Playing() || len(p.Queue()) != 1 {
			t.Fatal("manual choice reset deleted timing or moved playback")
		}
	})
}

// Catalogue cache and settings changes do not delete a version's timing, and off/on restores it.
func TestLyricOffsetCatalogueReload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := lyricsPlayer()
		defer p.stop()
		tr := track()
		p.Cue([]music.Track{tr})
		prov := &fakeLyricsProvider{res: source.Result{LRC: "[00:02.00]catalogue"}}
		defer swapLyricsProvider(func(source.Config) lyricsProvider { return prov })()
		p.lyricsLookup = prov
		p.Source = func(string) music.Source { return &lyricSource{} }
		p.loadLyrics(p.gen, p.sourceOf(&tr), tr)
		synctest.Wait()
		(<-ch)()
		key := p.LyricOffsetKey()
		if err := p.SetLyricOffset(key, -400*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if err := p.PreviewLyricOffset(key, 900*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		p.ClearLyricCache()
		if p.LyricOffsetKey() != key || p.LyricOffset() != 900*time.Millisecond {
			t.Fatal("cache clearing changed the visible timing")
		}
		cfg := source.DefaultConfig()
		cfg.TimeoutSeconds++
		p.SetLyricConfig(cfg)
		synctest.Wait()
		(<-ch)()
		if p.LyricOffsetKey() != key || p.LyricOffset() != -400*time.Millisecond {
			t.Fatal("catalogue settings reload lost saved timing or retained an unsaved preview")
		}
		p.SetLyricFallback(false)
		if p.LyricOffsetKey() != "" || p.LyricOffset() != 0 || !errors.Is(p.SetLyricOffset(key, 0), ErrStaleLyrics) {
			t.Fatal("disabled catalogue retained its timing target")
		}
		p.SetLyricFallback(true)
		synctest.Wait()
		(<-ch)()
		if p.LyricOffsetKey() != key || p.LyricOffset() != -400*time.Millisecond {
			t.Fatal("catalogue timing did not return after enabling")
		}
	})
}

type offsetRemoteSource struct {
	remoteFake
	timed *music.Lyrics
}

func (s *offsetRemoteSource) Can(cap string) bool                  { return cap == "lyrics" }
func (s *offsetRemoteSource) Lyrics(string) (*music.Lyrics, error) { return s.timed, nil }

// Remote source track changes invalidate old edits and restore the followed track's timing.
func TestLyricOffsetRemoteFollow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := lyricsPlayer()
		defer p.stop()
		first, second := track(), track()
		first.Source, second.Source, second.ID = "remote", "remote", "next"
		src := &offsetRemoteSource{remoteFake: remoteFake{cmd: make(chan string, 16)}, timed: &music.Lyrics{LRC: "[00:01.00]line"}}
		p.Source = func(string) music.Source { return src }
		p.now = func() time.Time { return time.Unix(1000, 0) }
		var polls []func()
		p.after = func(d time.Duration, fn func()) { polls = append(polls, fn) }
		lines := lyrics.Build(src.timed.LRC, "")
		p.Cue([]music.Track{second})
		p.SetLyrics(lines)
		secondKey := p.LyricOffsetKey()
		if err := p.SetLyricOffset(secondKey, -500*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		p.Cue([]music.Track{first, second})
		p.SetLyrics(lines)
		firstKey := p.LyricOffsetKey()
		if err := p.SetLyricOffset(firstKey, 100*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		r := &remote{src: src, started: true}
		p.remote = r
		p.follow(r, 1, &music.RemoteState{TrackID: second.ID, Position: 4000, Playing: true})
		if p.LyricOffsetKey() != "" || p.LyricOffset() != 0 || !errors.Is(p.SetLyricOffset(firstKey, 0), ErrStaleLyrics) {
			t.Fatal("remote follow retained an old lyric edit target")
		}
		synctest.Wait()
		(<-ch)()
		if p.LyricOffsetKey() != secondKey || p.LyricOffset() != -500*time.Millisecond || p.Position() != 4*time.Second {
			t.Fatal("remote follow did not restore its timing or moved playback")
		}
		src.set(&music.RemoteState{TrackID: second.ID, Position: 4000, Playing: true}, nil)
		polls[0]()
		(<-ch)()
		p.follow(r, 0, &music.RemoteState{TrackID: first.ID, Position: 5000, Playing: true})
		synctest.Wait()
		(<-ch)()
		if p.LyricOffsetKey() != firstKey || p.LyricOffset() != 100*time.Millisecond || p.Position() != 5*time.Second {
			t.Fatal("remote return did not restore its timing")
		}
	})
}

// A lyric result queued before cue or a manual choice cannot restore an obsolete timing target.
func TestLyricOffsetRejectsLateLoads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := lyricsPlayer()
		defer p.stop()
		tr := track()
		p.Cue([]music.Track{tr})
		p.loadLyrics(p.gen, &lyricSource{can: true, got: &music.Lyrics{LRC: "[00:01.00]old"}}, tr)
		synctest.Wait()
		late := <-ch
		other := tr
		other.ID = "next"
		p.Cue([]music.Track{other})
		p.SetLyrics(offsetLines())
		key := p.LyricOffsetKey()
		late()
		if p.LyricOffsetKey() != key {
			t.Fatal("late automatic result replaced the cue's timing target")
		}
		p.loadLyrics(p.gen, &lyricSource{can: true, got: &music.Lyrics{LRC: "[00:01.00]automatic"}}, other)
		synctest.Wait()
		late = <-ch
		if err := p.ApplyManualLyrics(&other, source.Result{LRC: "[00:02.00]manual"}); err != nil {
			t.Fatal(err)
		}
		key = p.LyricOffsetKey()
		if err := p.SetLyricOffset(key, time.Second); err != nil {
			t.Fatal(err)
		}
		late()
		if p.LyricOffsetKey() != key || p.LyricOffset() != time.Second {
			t.Fatal("late automatic result replaced manual timing")
		}
	})
}
