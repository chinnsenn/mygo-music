package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/lyrics/source"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

type manualSearcher struct {
	name   string
	search func(context.Context, source.Query) ([]source.Candidate, error)
	fetch  func(context.Context, source.Candidate) (source.Result, error)
}

func (s *manualSearcher) Name() string { return s.name }
func (s *manualSearcher) Find(context.Context, source.Query) (source.Result, error) {
	return source.Result{}, source.ErrNotFound
}
func (s *manualSearcher) Search(ctx context.Context, q source.Query) ([]source.Candidate, error) {
	return s.search(ctx, q)
}
func (s *manualSearcher) Fetch(ctx context.Context, c source.Candidate) (source.Result, error) {
	return s.fetch(ctx, c)
}

func manualSearchApp(t *testing.T) (*app, chan func()) {
	t.Helper()
	a := newTestApp()
	ch := posts(a)
	a.settings.LyricFallback = true
	a.pl.SetLyricFallback(true)
	tr := song("song", "Original", "Artist")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying.Set(true)
	a.pl.SetLyricStore(newLyricChoicesStore(filepath.Join(t.TempDir(), "choices.json")))
	return a, ch
}

// Same-count manual replacement updates the notch immediately. Reset clears
// the manual lines before the offline source's timed lyrics return through post.
func TestManualLyricsUpdateNotch(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	a.pl = player.New(func(fn func()) {
		a.post(func() { fn(); a.syncPlayer() })
	})
	a.pl.OnState = a.syncPlayer
	a.pl.Source = a.sourceByID
	a.pl.SetLyricStore(newLyricChoicesStore(filepath.Join(t.TempDir(), "choices.json")))
	a.pl.SetLyricFallback(true)
	tr := song("manual", "星光与海风", "清风乐队")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	fake(a).lyrics = func(string) (*music.Lyrics, error) {
		return &music.Lyrics{LRC: "[00:10.00]原来的海风轻轻吹过\n[00:20.00]原来的下一句"}, nil
	}
	a.settings.Notch, a.settings.NotchLyrics = true, true
	n := &notch{a: a, w0: 185, h0: 32, real: true, winW: notchWindowW, winH: notchWindowH}
	a.notch = n
	a.pl.Hold(12 * time.Second)
	tt := ui.NewTester(n.view, n.winW, n.winH)
	previous := ""
	for _, text := range []string{notchCurrentSample, notchNextSample} {
		res := source.Result{LRC: "[00:10.00]" + text + "\n[00:20.00]远方还有回响"}
		if err := a.pl.ApplyManualLyrics(a.pl.Current(), res); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		notchLyricVisible(t, tt, text, true)
		if previous != "" {
			notchLyricVisible(t, tt, previous, false)
		}
		previous = text
	}
	if err := a.pl.ResetManualLyrics(a.pl.Current()); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	notchLyricVisible(t, tt, previous, false)
	if lines, loaded := a.pl.Lyrics(); len(lines) != 0 || loaded {
		t.Fatal("reset did not immediately clear manual lyrics")
	}
	until(t, ch, func() bool { _, loaded := a.pl.Lyrics(); return loaded })
	settled(tt)
	notchLyricVisible(t, tt, "原来的海风轻轻吹过", true)
	if a.pl.HasManualLyrics(a.pl.Current()) || a.pl.Position() != 12*time.Second {
		t.Fatal("reset retained choice or changed playback")
	}
}

// Editing the search form, previewing and applying persist lyrics without playback changes.
func TestManualLyricSearchInteraction(t *testing.T) {
	a, ch := manualSearchApp(t)
	a.pl.Hold(32 * time.Second)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(T("Search Lyrics…")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	s := a.lyricSearch
	t.Logf("lyric search open=%v signal=%v texts=%q", s.open, s.openSignal.Get(), tt.Texts())
	defer s.close()
	queries := make(chan source.Query, 1)
	cand := source.Candidate{Provider: "test", Ref: "one", Title: "Correct recording", Artist: "Artist", Duration: 200 * time.Second}
	s.providers = []source.Searcher{&manualSearcher{name: "test", search: func(_ context.Context, q source.Query) ([]source.Candidate, error) {
		queries <- q
		return []source.Candidate{cand}, nil
	}, fetch: func(context.Context, source.Candidate) (source.Result, error) {
		return source.Result{LRC: "[00:01.00]chosen", Translation: "[00:01.00]translation"}, nil
	}}}
	if err := tt.Click(T("Song Title")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Correct title")
	tt.Key(0, ui.KeyEnter)
	until(t, ch, func() bool { return !s.searching })
	settled(tt)
	if q := <-queries; q.Title != "Correct title" || q.Artist != "Artist" {
		t.Fatalf("query %+v", q)
	}
	if err := tt.Click(Tf("Preview lyrics: %s", cand.Title)); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return !s.previewLoading })
	settled(tt)
	if err := tt.Click(T("Use These Lyrics")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	lines, loaded := a.pl.Lyrics()
	if !loaded || len(lines) != 1 || lines[0].Text != "chosen" || lines[0].Translation != "translation" {
		t.Fatalf("applied %+v", lines)
	}
	if s.open || !a.pl.HasManualLyrics(a.pl.Current()) || a.pl.Position() != 32*time.Second {
		t.Fatal("apply did not preserve playback/save choice")
	}
	a.openLyricSearch(a.pl.Current())
	settled(tt)
	if err := tt.Click(T("Restore Automatic Lyrics")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.pl.HasManualLyrics(a.pl.Current()) {
		t.Fatal("reset retained saved choice")
	}
}

// Playing a fresh copy of the same song refreshes the subtitle and the Search Lyrics artist.
func TestManualLyricSearchPrefillAfterReplay(t *testing.T) {
	a, _ := manualSearchApp(t)
	old := song("replayed-song", "Night Train", "3.1M plays")
	fresh := song(old.ID, old.Name, "Jony J")
	old.Source, fresh.Source = "fake", "fake"
	a.pl.Cue([]music.Track{old})
	a.pl.SetLyrics(nil)
	a.pl.Hold(time.Second)
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	if !tt.HasText("3.1M plays") {
		t.Fatal("the saved track's artist was not shown before replay")
	}
	a.pl.Cue([]music.Track{fresh})
	a.pl.SetLyrics(nil)
	settled(tt)
	if !tt.HasText("Jony J") || tt.HasText("3.1M plays") {
		t.Fatalf("Now Playing kept the saved track's artist: %q", tt.Texts())
	}
	if err := tt.Click(T("More")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(T("Search Lyrics…")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	s := a.lyricSearch
	if s == nil || !s.open || s.singerInput.Peek() != "Jony J" {
		t.Fatal("Search Lyrics did not prefill the current artist")
	}
}

// The current-song entry is unavailable off; closing or disabling cancels active jobs.
func TestManualLyricSearchGatingAndDismissal(t *testing.T) {
	a, _ := manualSearchApp(t)
	a.settings.LyricFallback = false
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(T("Search Lyrics…")); err == nil {
		t.Fatal("disabled entry is usable")
	}
	tt.CloseMenu()
	a.openLyricSearch(a.pl.Current())
	if a.lyricSearch != nil {
		t.Fatal("disabled open accepted")
	}
	a.settings.LyricFallback = true
	a.openLyricSearch(a.pl.Current())
	s := a.lyricSearch
	ctx, cancel := context.WithCancel(context.Background())
	s.searchCancel = cancel
	settled(tt)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if s.open || ctx.Err() == nil || !a.nowPlaying.Get() {
		t.Fatal("Escape failed to cancel search or closed Now Playing")
	}
	a.openLyricSearch(a.pl.Current())
	s = a.lyricSearch
	ctx, cancel = context.WithCancel(context.Background())
	s.previewCancel = cancel
	a.settings.LyricFallback = false
	a.syncLyricSearch()
	if s.open || ctx.Err() == nil {
		t.Fatal("switch off did not cancel preview")
	}
	a.settings.LyricFallback = true
	a.openLyricSearch(a.pl.Current())
	s = a.lyricSearch
	a.pl.Cue([]music.Track{song("next", "Next", "Artist")})
	a.syncLyricSearch()
	if s.open {
		t.Fatal("track change left old search active")
	}
}

// An older preview cannot replace the new selection, even when its provider ignores cancellation.
func TestManualLyricPreviewRejectsStaleReply(t *testing.T) {
	a, ch := manualSearchApp(t)
	a.openLyricSearch(a.pl.Current())
	s := a.lyricSearch
	defer s.close()
	entered := make(chan struct{})
	release := make(chan struct{})
	s.providers = []source.Searcher{&manualSearcher{name: "test", fetch: func(_ context.Context, c source.Candidate) (source.Result, error) {
		if c.Ref == "old" {
			close(entered)
			<-release
		}
		return source.Result{LRC: "[00:01.00]" + c.Ref}, nil
	}}}
	s.selectCandidate(source.Candidate{Provider: "test", Ref: "old"})
	<-entered
	s.selectCandidate(source.Candidate{Provider: "test", Ref: "new"})
	runPost(t, ch)
	close(release)
	runPost(t, ch)
	if s.previewResult == nil || s.previewLines[0].Text != "new" {
		t.Fatal("old preview replaced selected lyrics")
	}
	a.settings.LyricFallback = false
	if err := s.applyChosen(); err == nil || a.pl.HasManualLyrics(a.pl.Current()) {
		t.Fatal("disabled late apply saved lyrics")
	}
}

// Partial search failures keep results, and failed/untimed previews cannot be applied.
func TestManualLyricSearchPartialAndUnusable(t *testing.T) {
	a, ch := manualSearchApp(t)
	a.openLyricSearch(a.pl.Current())
	s := a.lyricSearch
	defer s.close()
	cand := source.Candidate{Provider: "good", Ref: "one", Title: "Song"}
	s.providers = []source.Searcher{
		&manualSearcher{name: "bad", search: func(context.Context, source.Query) ([]source.Candidate, error) { return nil, errors.New("offline") }},
		&manualSearcher{name: "good", search: func(context.Context, source.Query) ([]source.Candidate, error) { return []source.Candidate{cand}, nil }, fetch: func(context.Context, source.Candidate) (source.Result, error) {
			return source.Result{Plain: "no timing"}, nil
		}},
	}
	s.submitSearch()
	runPost(t, ch)
	if len(s.candidates) != 1 || s.srcErrors["bad"] == "" {
		t.Fatal("partial results lost")
	}
	s.selectCandidate(cand)
	runPost(t, ch)
	if s.previewResult != nil || s.previewErr == "" {
		t.Fatal("untimed result allowed")
	}
	if err := s.applyChosen(); err == nil {
		t.Fatal("unusable preview applied")
	}
}

// Persistent choices round-trip, while an unsuccessful save leaves the prior choice intact.
func TestManualLyricStoreRoundTripAndFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "choices.json")
	s := newLyricChoicesStore(path)
	res := source.Result{LRC: "[00:01.00]chosen", Translation: "[00:01.00]translated", Source: "test"}
	if err := s.Set("key", res); err != nil {
		t.Fatal(err)
	}
	reloaded := newLyricChoicesStore(path)
	if got, ok := reloaded.Get("key"); !ok || got != res {
		t.Fatalf("saved %+v", got)
	}
	s.path = filepath.Join(path, "cannot-write")
	if err := s.Set("key", source.Result{LRC: "changed"}); err == nil {
		t.Fatal("expected write failure")
	}
	if got, _ := s.Get("key"); got != res {
		t.Fatal("failed write changed memory")
	}
	if err := s.Delete("key"); err == nil {
		t.Fatal("expected delete failure")
	}
	if _, ok := s.Get("key"); !ok {
		t.Fatal("failed delete lost choice")
	}
	if err := reloaded.Delete("key"); err != nil {
		t.Fatal(err)
	}
	if _, ok := newLyricChoicesStore(path).Get("key"); ok {
		t.Fatal("deleted choice reappeared")
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := newLyricChoicesStore(path).Set("new", res); err == nil {
		t.Fatal("corrupt choices silently overwritten")
	}
}

// With MM_FRAMES set, show the search and chosen preview at the minimum window size.
func TestManualLyricSearchFrames(t *testing.T) {
	dir := framesDir(t)
	a, _ := manualSearchApp(t)
	a.openLyricSearch(a.pl.Current())
	s := a.lyricSearch
	defer s.close()
	cand := source.Candidate{Provider: "NetEase Cloud Music", Ref: "live", Title: "Correct recording · Live", Artist: "Artist", Album: "Live album", Duration: 200 * time.Second}
	s.candidates = []source.Candidate{cand, {Provider: "QQ Music", Ref: "studio", Title: "Studio recording", Artist: "Artist", Duration: 190 * time.Second}}
	s.selectedCandidate = &cand
	res := source.Result{LRC: "[00:01.00]The opening line\n[00:06.00]The next line\n[00:12.00]A final line", Translation: "[00:01.00]Translated opening line", Source: cand.Provider}
	s.previewResult = &res
	s.previewLines = lyrics.FromSource(&music.Lyrics{LRC: res.LRC, Translation: res.Translation})
	tt := ui.NewTester(a.view, 880, 580)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		settled(tt)
		name := "manual-lyrics-light.png"
		if dark {
			name = "manual-lyrics-dark.png"
		}
		saveFrame(t, dir, name, tt.Image())
	}
}
