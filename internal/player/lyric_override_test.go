package player

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"mygo-music/internal/lyrics/source"
	"mygo-music/internal/music"
)

type manualTestStore struct {
	data map[string]source.Result
	err  error
}

func (s *manualTestStore) Get(k string) (source.Result, bool) { r, ok := s.data[k]; return r, ok }
func (s *manualTestStore) Set(k string, r source.Result) error {
	if s.err != nil {
		return s.err
	}
	s.data[k] = r
	return nil
}
func (s *manualTestStore) Delete(k string) error {
	if s.err != nil {
		return s.err
	}
	delete(s.data, k)
	return nil
}

// A queued automatic response must not replace a subsequently chosen lyric.
func TestManualLyricsRejectLateAutomatic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := lyricsPlayer()
		defer p.stop()
		tr := track()
		p.Cue([]music.Track{tr})
		p.Hold(42 * time.Second)
		p.loadLyrics(p.gen, &lyricSource{can: true, got: &music.Lyrics{LRC: "[00:01.00]automatic"}}, tr)
		synctest.Wait()
		var late func()
		select {
		case late = <-ch:
		default:
			t.Fatal("missing automatic response")
		}
		if err := p.ApplyManualLyrics(&tr, source.Result{LRC: "[00:02.00]chosen"}); err != nil {
			t.Fatal(err)
		}
		late()
		lines, _ := p.Lyrics()
		if len(lines) != 1 || lines[0].Text != "chosen" {
			t.Fatalf("late auto overwrote manual: %+v", lines)
		}
		if p.Position() != 42*time.Second || p.Current().ID != tr.ID || len(p.Queue()) != 1 {
			t.Fatal("manual choice changed playback")
		}
	})
}

// Saved choices survive off/on and a new player, while reset restores source lyrics.
func TestManualLyricsPersistToggleAndReset(t *testing.T) {
	p, ch := lyricsPlayer()
	defer p.stop()
	tr := track()
	p.Cue([]music.Track{tr})
	original := &lyricSource{can: true, got: &music.Lyrics{LRC: "[00:01.00]source"}}
	p.Source = func(string) music.Source { return original }
	store := &manualTestStore{data: make(map[string]source.Result)}
	p.SetLyricStore(store)
	if err := p.ApplyManualLyrics(&tr, source.Result{LRC: "[00:02.00]manual"}); err != nil {
		t.Fatal(err)
	}
	p.SetLyricFallback(false)
	awaitLine(t, p, ch, "source")
	if !p.HasManualLyrics(&tr) {
		t.Fatal("switch off deleted choice")
	}
	p.SetLyricFallback(true)
	awaitLine(t, p, ch, "manual")
	cfg := source.DefaultConfig()
	cfg.TimeoutSeconds = 20
	p.SetLyricConfig(cfg)
	awaitLine(t, p, ch, "manual")
	other, _ := lyricsPlayer()
	defer other.stop()
	other.SetLyricStore(store)
	other.Cue([]music.Track{tr})
	other.loadLyrics(other.gen, original, tr)
	lines, _ := other.Lyrics()
	if len(lines) != 1 || lines[0].Text != "manual" {
		t.Fatal("new player did not restore choice")
	}
	if err := p.ResetManualLyrics(&tr); err != nil {
		t.Fatal(err)
	}
	awaitLine(t, p, ch, "source")
	if p.HasManualLyrics(&tr) {
		t.Fatal("reset retained choice")
	}
}

// Every immediate lyric replacement or clearing notifies once. Async source
// completions still travel through post, rather than emitting a second notice.
func TestManualLyricsStateNotifications(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, ch := lyricsPlayer()
		p.lyricsLookup = &fakeLyricsProvider{}
		defer p.stop()
		tr := track()
		p.Cue([]music.Track{tr})
		p.Source = func(string) music.Source { return &lyricSource{} }
		notices := 0
		p.OnState = func() { notices++ }
		apply := func(text string) {
			t.Helper()
			before := notices
			if err := p.ApplyManualLyrics(&tr, source.Result{LRC: "[00:01.00]" + text}); err != nil {
				t.Fatal(err)
			}
			if notices != before+1 {
				t.Fatalf("replacement notices %d, want %d", notices, before+1)
			}
			lines, loaded := p.Lyrics()
			if !loaded || len(lines) != 1 || lines[0].Text != text {
				t.Fatalf("replacement not visible: %+v", lines)
			}
		}
		apply("此刻星光落在你肩上")
		apply("下一句陪你走到天亮")
		before := notices
		p.SetLyricFallback(false)
		if lines, loaded := p.Lyrics(); len(lines) != 0 || loaded || notices != before+1 {
			t.Fatal("disabling manual lyrics did not clear and notify exactly once")
		}
		p.SetLyricFallback(false)
		if notices != before+1 {
			t.Fatal("unchanged fallback emitted another notice")
		}
		synctest.Wait()
		awaitLyrics(t, p, ch)
		before = notices
		p.SetLyricFallback(true)
		if notices != before+1 {
			t.Fatal("restored manual lyrics did not notify exactly once")
		}
		before = notices
		if err := p.ResetManualLyrics(&tr); err != nil {
			t.Fatal(err)
		}
		if lines, loaded := p.Lyrics(); len(lines) != 0 || loaded || notices != before+1 {
			t.Fatal("reset did not immediately clear and notify exactly once")
		}
		synctest.Wait()
		awaitLyrics(t, p, ch)

		// An automatic catalogue result must disappear when fallback is disabled.
		p.lyricsLookup = &fakeLyricsProvider{res: source.Result{LRC: "[00:01.00]catalogue"}}
		p.loadLyrics(p.gen, &lyricSource{}, tr)
		synctest.Wait()
		awaitLine(t, p, ch, "catalogue")
		before = notices
		p.SetLyricFallback(false)
		if lines, loaded := p.Lyrics(); len(lines) != 0 || !loaded || notices != before+1 {
			t.Fatal("catalogue disable did not clear and notify exactly once")
		}
	})
}

// Invalid, stale, disabled and failed persistence never mutate manual lyrics.
func TestManualLyricsTrustBoundary(t *testing.T) {
	p, _ := lyricsPlayer()
	defer p.stop()
	tr := track()
	tr.Source = "one"
	p.Cue([]music.Track{tr})
	store := &manualTestStore{data: make(map[string]source.Result)}
	p.SetLyricStore(store)
	res := source.Result{LRC: "[00:01.00]chosen"}
	other := tr
	other.Source = "two"
	if !errors.Is(p.ApplyManualLyrics(&other, res), ErrStaleTrack) {
		t.Fatal("accepted another source's equal ID")
	}
	if !errors.Is(p.ResetManualLyrics(&other), ErrStaleTrack) {
		t.Fatal("reset another source's choice")
	}
	if !errors.Is(p.ApplyManualLyrics(&tr, source.Result{Plain: "untimed"}), ErrUnusableLyrics) {
		t.Fatal("accepted untimed lyrics")
	}
	failure := errors.New("disk full")
	store.err = failure
	if !errors.Is(p.ApplyManualLyrics(&tr, res), failure) || p.HasManualLyrics(&tr) {
		t.Fatal("failed save changed choice")
	}
	store.err = nil
	if err := p.ApplyManualLyrics(&tr, res); err != nil {
		t.Fatal(err)
	}
	store.err = failure
	if !errors.Is(p.ResetManualLyrics(&tr), failure) || !p.HasManualLyrics(&tr) {
		t.Fatal("failed delete changed choice")
	}
	p.SetLyricFallback(false)
	if !errors.Is(p.ApplyManualLyrics(&tr, res), ErrLyricFallbackDisabled) || !errors.Is(p.ResetManualLyrics(&tr), ErrLyricFallbackDisabled) {
		t.Fatal("disabled manual actions allowed")
	}
	a := music.Track{Source: "a", ID: "b:c"}
	b := music.Track{Source: "a:b", ID: "c"}
	if TrackKey(&a) == TrackKey(&b) {
		t.Fatal("track keys collide")
	}
}
