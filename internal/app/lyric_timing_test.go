// [INPUT]: Deterministic Now Playing, Stage, notch, and caption fixtures.
// [OUTPUT]: Timing interaction regressions and optional Now Playing preview images.
// [POS]: The app’s lyric timing UI tests.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
	"mygo-music/internal/speech"
)

func timingTestApp() *app {
	a := newTestApp()
	track := song("timing", "The Night Air", "North Shore")
	track.Source = "fake"
	a.pl.Cue([]music.Track{track})
	a.pl.SetLyrics(lyrics.Build("[00:01.00]The sky goes green at the edges\n[00:05.00]And everyone stops to look\n[00:12.00]Nobody says a word", "[00:05.00]Everyone stops"))
	a.pl.Seek(5200 * time.Millisecond)
	a.nowPlaying.Set(true)
	a.npPane.Set(paneLyrics)
	return a
}

func chooseTimingMenu(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click(T("More")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(T("Adjust Lyric Timing…")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// Split Lyrics keeps following paused timing changes and dismisses through outside presses and shortcuts.
func TestLyricTimingLyricsControls(t *testing.T) {
	a := timingTestApp()
	a.settings.LyricFallback = false
	store := newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))
	a.pl.SetLyricOffsetStore(store)
	key := a.pl.LyricOffsetKey()
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	chooseTimingMenu(t, tt)
	tt.Key(0, ui.KeyLeft)
	if got, _ := store.Get(key); got != -100*time.Millisecond {
		t.Fatalf("keyboard step saved %v", got)
	}
	tt.Key(ui.Shift, ui.KeyRight)
	if got := a.pl.LyricOffset(); got != 900*time.Millisecond || a.lyricAt != 0 || a.pl.Playing() {
		t.Fatalf("shifted paused timeline: offset %v, line %d, playing %v", got, a.lyricAt, a.pl.Playing())
	}
	tt.Key(0, ui.KeyEscape)
	if !a.nowPlaying.Peek() || a.lyricTiming.Peek() != nil {
		t.Fatal("Escape did not dismiss just the timing panel")
	}
	chooseTimingMenu(t, tt)
	if err := tt.Click(T("Reset")); err != nil {
		t.Fatal(err)
	}
	if saved, exists := store.Get(key); saved != 0 || exists || a.pl.LyricOffset() != 0 {
		t.Fatalf("reset left saved timing %v (%v), offset %v", saved, exists, a.pl.LyricOffset())
	}
	tt.ClickAt(ui.Point{X: 48, Y: 160})
	if !a.nowPlaying.Peek() || a.lyricTiming.Peek() != nil {
		t.Fatal("outside press did not dismiss just the timing panel")
	}
	chooseTimingMenu(t, tt)
	tt.Key(ui.Cmd, ui.Key3)
	if a.npPane.Peek() != paneQueue || a.lyricTiming.Peek() != nil {
		t.Fatal("the pane shortcut left the panel open")
	}
	chooseTimingMenu(t, tt)
	tt.Key(ui.Cmd, ui.KeyF)
	if a.nowPlaying.Peek() || a.lyricTiming.Peek() != nil {
		t.Fatal("the search shortcut left Now Playing or its timing panel open")
	}
}

// Stage keeps its slider preview, pointer steps, and save-on-release behavior.
func TestLyricTimingStageControls(t *testing.T) {
	a := timingTestApp()
	a.npPane.Set(paneStage)
	store := newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))
	a.pl.SetLyricOffsetStore(store)
	key := a.pl.LyricOffsetKey()
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	chooseTimingMenu(t, tt)
	tt.Key(0, ui.KeyLeft)
	tt.Key(ui.Shift, ui.KeyRight)
	slider, ok := tt.AccessByRole(ui.RoleSlider, T("Lyric Timing"))
	if !ok || slider.Bounds.W <= 0 {
		t.Fatal("timing slider is unavailable")
	}
	mid := slider.Bounds.Center()
	tt.PressButton(ui.Point{X: mid.X + 0.5, Y: mid.Y}, 0, 1)
	if got := a.pl.LyricOffset(); got != 0 {
		t.Fatalf("near-center preview: offset %v", got)
	}
	later := ui.Point{X: mid.X + (slider.Bounds.W-14)/4, Y: mid.Y}
	tt.MoveTo(later)
	if got := a.pl.LyricOffset(); got != 5*time.Second {
		t.Fatalf("held slider preview %v, want 5s", got)
	}
	if got, _ := store.Get(key); got != 900*time.Millisecond {
		t.Fatalf("held drag wrote %v before release", got)
	}
	tt.ReleaseButton(later, 0)
	if got, _ := store.Get(key); got != 5*time.Second {
		t.Fatalf("release saved %v, want 5s", got)
	}
	if err := tt.Click(T("Earlier")); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.LyricOffset(); got != 4900*time.Millisecond {
		t.Fatalf("Earlier set %v", got)
	}
	tt.PressButton(later, 0, 1)
	tt.Key(0, ui.KeyEscape)
	tt.ReleaseButton(later, 0)
	if got, _ := store.Get(key); got != 5*time.Second || a.lyricTiming.Peek() != nil {
		t.Fatalf("closing during a drag saved %v and left panel open: %v", got, a.lyricTiming.Peek() != nil)
	}
}

func lyricTimingRowCenter(t *testing.T, tt *ui.Tester, label string) ui.Point {
	t.Helper()
	row, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok || row.Bounds.H <= 0 {
		t.Fatalf("lyric row %q is unavailable", label)
	}
	return row.Bounds.Center()
}

// A held click aligns at press, supports undo including reset, and leaves the audio untouched.
func TestLyricTimingClickAtPressAndUndo(t *testing.T) {
	a := timingTestApp()
	a.settings.LyricFallback = false
	const line = "And everyone stops to look"
	store := newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))
	a.pl.SetLyricOffsetStore(store)
	key := a.pl.LyricOffsetKey()
	a.pl.Hold(5201*time.Millisecond + 660*time.Microsecond)
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	chooseTimingMenu(t, tt)
	settled(tt)
	point := lyricTimingRowCenter(t, tt, line)
	tt.PressButton(point, 0, 1)
	a.pl.Hold(6 * time.Second)
	settled(tt)
	tt.ReleaseButton(point, 0)
	if saved, _ := store.Get(key); saved != 202*time.Millisecond || a.pl.Position() != 6*time.Second || !a.pl.Playing() || a.lyricTiming.Peek() == nil {
		t.Fatalf("held click saved %v at playback %v", saved, a.pl.Position())
	}
	if err := tt.Click(T("Undo")); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.LyricOffset(); got != 0 {
		t.Fatalf("undo click left %v", got)
	}
	tt.Key(ui.Shift, ui.KeyRight)
	if got := a.pl.LyricOffset(); got != time.Second {
		t.Fatalf("Shift+Right after Undo saved %v, want 1s", got)
	}
	if err := tt.Click(T("Reset")); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.LyricOffset(); got != 0 {
		t.Fatalf("Reset left %v, want 0s", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := a.pl.LyricOffset(); got != time.Second {
		t.Fatalf("Cmd+Z after Reset restored %v, want 1s", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := a.pl.LyricOffset(); got != time.Second {
		t.Fatalf("undo reset should restore 1s once, got %v", got)
	}
	a.pl.Hold(25 * time.Second)
	settled(tt)
	a.toast.Set("")
	// Even the last line is more than ten seconds behind playback.
	if err := tt.Click("Nobody says a word"); err != nil {
		t.Fatal(err)
	}
	if a.pl.LyricOffset() != time.Second || a.pl.Position() != 25*time.Second || a.toast.Peek() == "" {
		t.Fatal("out-of-range click changed timing or playback, or omitted feedback")
	}
	if err := tt.Click(T("Done")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if err := tt.Click("Nobody says a word"); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Position(); got != 13*time.Second {
		t.Fatalf("ordinary click sought to %v", got)
	}
}

// Dragging interpolates from the held audio time through unequal measured row gaps and saves only on release.
func TestLyricTimingDragAcrossUnequalRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		drag float32
		want time.Duration
	}{{"up", -0.25, -1750 * time.Millisecond}, {"down", 0.25, time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			a := timingTestApp()
			a.settings.LyricFallback = false
			store := newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))
			a.pl.SetLyricOffsetStore(store)
			key := a.pl.LyricOffsetKey()
			position := 5 * time.Second
			if tc.drag < 0 {
				position = 6500 * time.Millisecond
			}
			a.pl.Hold(position)
			// Keep the rows wrapped and fully visible. Accessibility reports
			// the clipped box of a row that crosses the viewport edge.
			tt := ui.NewTester(a.view, 880, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			settled(tt)
			chooseTimingMenu(t, tt)
			settled(tt)
			mid := lyricTimingRowCenter(t, tt, "And everyone stops to look")
			other := lyricTimingRowCenter(t, tt, "The sky goes green at the edges")
			if tc.drag < 0 {
				other = lyricTimingRowCenter(t, tt, "Nobody says a word")
			}
			to := ui.Point{X: mid.X, Y: mid.Y + abs32(other.Y-mid.Y)*tc.drag}
			tt.PressButton(mid, 0, 1)
			a.pl.Hold(8 * time.Second)
			settled(tt)
			tt.MoveTo(to)
			preview := a.pl.LyricOffset()
			if (preview-tc.want).Abs() > 10*time.Millisecond || a.npHeld.Peek() || a.pl.Position() != 8*time.Second {
				t.Fatalf("drag preview %v, want %v, playback %v", preview, tc.want, a.pl.Position())
			}
			if _, exists := store.Get(key); exists {
				t.Fatal("held drag wrote an offset")
			}
			tt.ReleaseButton(to, 0)
			if saved, _ := store.Get(key); saved != preview || a.pl.Position() != 8*time.Second || !a.nowPlaying.Peek() {
				t.Fatalf("release saved %v, playback %v", saved, a.pl.Position())
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := a.pl.LyricOffset(); got != 0 {
				t.Fatalf("drag undo left %v", got)
			}
			tt.Key(0, ui.KeyRight)
			if got := a.pl.LyricOffset(); got != 100*time.Millisecond {
				t.Fatalf("keyboard step after drag saved %v", got)
			}
		})
	}
}

// A drag after browsing starts from the visible lyrics, even after the wheel pause expires.
func TestLyricTimingDragAfterWheelBrowse(t *testing.T) {
	a := timingTestApp()
	a.settings.LyricFallback = false
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	chooseTimingMenu(t, tt)
	settled(tt)
	beforeWheel := a.lyricScroll.Y()
	tt.Scroll(lyricTimingRowCenter(t, tt, "And everyone stops to look"), 0, 72)
	tt.Advance(1300 * time.Millisecond)
	beforeDrag := a.lyricScroll.Y()
	if beforeDrag-beforeWheel < 50 {
		t.Fatalf("wheel moved the lyrics from %.1f to %.1f", beforeWheel, beforeDrag)
	}
	start := lyricTimingRowCenter(t, tt, "Nobody says a word")
	end := ui.Point{X: start.X, Y: start.Y - 12}
	tt.PressButton(start, 0, 1)
	tt.MoveTo(end)
	if moved := a.lyricScroll.Y() - beforeDrag; abs32(moved-12) > lyricSnapDistance+1 {
		t.Fatalf("12 px drag moved the browsed lyrics by %.1f px", moved)
	}
	if offset := a.pl.LyricOffset(); offset >= 0 || a.pl.Position() != 5200*time.Millisecond {
		t.Fatalf("drag preview offset %v at playback %v", offset, a.pl.Position())
	}
	tt.ReleaseButton(end, 0)
}

// Large downward drags clamp without pulling Now Playing, and Escape cancels an active preview.
func TestLyricTimingDragClampAndCancel(t *testing.T) {
	a := timingTestApp()
	a.settings.LyricFallback = false
	a.pl.SetLyrics(lyrics.Build("[00:01.00]First line\n[00:25.00]Middle line\n[00:50.00]Final line", "[00:25.00]Translated middle line"))
	store := newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))
	a.pl.SetLyricOffsetStore(store)
	key := a.pl.LyricOffsetKey()
	a.pl.Hold(25 * time.Second)
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	chooseTimingMenu(t, tt)
	settled(tt)
	start := lyricTimingRowCenter(t, tt, "Middle line")
	end := ui.Point{X: start.X, Y: start.Y + 150}
	tt.PressButton(start, 0, 1)
	tt.MoveTo(end)
	tt.ReleaseButton(end, 0)
	if saved, _ := store.Get(key); saved != player.MaxLyricOffset || !a.nowPlaying.Peek() || a.npHeld.Peek() || a.pl.Position() != 25*time.Second {
		t.Fatalf("large drag saved %v at %v, Now Playing open %v", saved, a.pl.Position(), a.nowPlaying.Peek())
	}
	a.pl.Hold(35 * time.Second)
	settled(tt)
	start = lyricTimingRowCenter(t, tt, "Middle line")
	end = ui.Point{X: start.X, Y: start.Y - 140}
	tt.PressButton(start, 0, 1)
	tt.MoveTo(end)
	if got := a.pl.LyricOffset(); got != -player.MaxLyricOffset {
		t.Fatalf("large upward preview was %v", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.ReleaseButton(end, 0)
	if saved, _ := store.Get(key); saved != player.MaxLyricOffset || a.pl.LyricOffset() != saved || a.pl.Position() != 35*time.Second || a.lyricTiming.Peek() != nil || !a.nowPlaying.Peek() {
		t.Fatalf("canceled drag left saved %v, preview %v, playback %v", saved, a.pl.LyricOffset(), a.pl.Position())
	}
}

// Done keeps saved timing and playback, restores either pane's tabs, and lets them switch panes.
func TestLyricTimingDoneRestoresTabs(t *testing.T) {
	language := i18n.Language()
	defer i18n.SetLanguage(language)
	for _, language := range []string{i18n.English, i18n.Chinese} {
		for _, pane := range []struct {
			name string
			id   int
		}{{"lyrics", paneLyrics}, {"stage", paneStage}} {
			t.Run(language+"/"+pane.name, func(t *testing.T) {
				i18n.SetLanguage(language)
				a := timingTestApp()
				store := newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))
				a.pl.SetLyricOffsetStore(store)
				key := a.pl.LyricOffsetKey()
				a.pl.Hold(5200 * time.Millisecond)
				a.npPane.Set(pane.id)
				position, playing := a.pl.Position(), a.pl.Playing()
				tt := ui.NewTester(a.view, 880, 580)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.MoveTo(ui.Point{X: 440, Y: 290})
				settled(tt)
				chooseTimingMenu(t, tt)
				if pane.id == paneStage {
					if err := tt.Click(T("Later")); err != nil {
						t.Fatal(err)
					}
				} else {
					tt.Key(0, ui.KeyRight)
				}
				if err := tt.Click(T("Done")); err != nil {
					t.Fatal(err)
				}
				settled(tt)
				if saved, _ := store.Get(key); saved != 100*time.Millisecond || a.pl.LyricOffset() != saved {
					t.Fatalf("Done retained saved timing %v, player offset %v", saved, a.pl.LyricOffset())
				}
				if !a.nowPlaying.Peek() || a.lyricTiming.Peek() != nil || a.npPane.Peek() != pane.id || a.pl.Position() != position || a.pl.Playing() != playing {
					t.Fatal("Done changed the selected pane or playback, or left timing open")
				}
				if err := tt.Click(T("Up Next")); err != nil {
					t.Fatal(err)
				}
				settled(tt)
				if a.npPane.Peek() != paneQueue || !a.nowPlaying.Peek() || a.pl.LyricOffset() != 100*time.Millisecond || a.pl.Position() != position || a.pl.Playing() != playing {
					t.Fatal("the restored tab did not switch panes while preserving timing and playback")
				}
			})
		}
	}
}

// A right click captures the current audio position and a left click seeks to the updated line.
func TestLyricTimingAlignAndSeek(t *testing.T) {
	a := timingTestApp()
	key := a.pl.LyricOffsetKey()
	if err := a.pl.SetLyricOffset(key, -time.Second); err != nil {
		t.Fatal(err)
	}
	a.pl.Seek(7201*time.Millisecond + 660*time.Microsecond)
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	line := "And everyone stops to look"
	if err := tt.RightClick(line); err != nil {
		t.Fatal(err)
	}
	a.pl.Seek(9 * time.Second) // The audio position can advance as the menu waits.
	if err := tt.ChooseMenuItem(T("Align This Line to Now")); err != nil {
		t.Fatal(err)
	}
	if a.pl.Position() != 9*time.Second || a.pl.LyricOffset() != 2202*time.Millisecond {
		t.Fatalf("align produced position %v and offset %v", a.pl.Position(), a.pl.LyricOffset())
	}
	if err := tt.Click(line); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Position(); got != 7202*time.Millisecond {
		t.Fatalf("line sought to %v", got)
	}
	a.pl.Seek(25 * time.Second)
	a.toast.Set("")
	settled(tt)
	if err := tt.RightClick(line); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(T("Align This Line to Now")); err != nil {
		t.Fatal(err)
	}
	if a.pl.LyricOffset() != 2202*time.Millisecond || a.pl.Position() != 25*time.Second || a.toast.Peek() == "" {
		t.Fatal("out-of-range alignment changed playback or timing without reporting the limit")
	}
}

// Seeking an adjusted lyric past an endpoint stays within the audio.
func TestLyricTimingSeekBoundaries(t *testing.T) {
	a := timingTestApp()
	a.pl.SetLyrics(lyrics.Build("[00:01.00]Opening line\n[03:19.00]Last line", ""))
	key := a.pl.LyricOffsetKey()
	tt := ui.NewTester(a.view, 1180, 780)
	if err := a.pl.SetLyricOffset(key, -2*time.Second); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if err := tt.Click("Opening line"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Position() != 0 {
		t.Fatalf("the opening line sought to %v", a.pl.Position())
	}
	if err := a.pl.SetLyricOffset(key, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Last line"); err != nil {
		t.Fatal(err)
	}
	if pos := a.pl.Position(); pos < 199*time.Second || pos >= a.pl.Duration() {
		t.Fatalf("the last line sought to %v of %v", pos, a.pl.Duration())
	}
}

// Switching versions or tracks dismisses a panel while keeping saved edits with the old version.
func TestLyricTimingDismissesStaleVersion(t *testing.T) {
	a := timingTestApp()
	track := *a.pl.Current()
	original, _ := a.pl.Lyrics()
	key := a.pl.LyricOffsetKey()
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	chooseTimingMenu(t, tt)
	tt.Key(0, ui.KeyRight)
	a.pl.SetLyrics(lyrics.Build("[00:01.00]New opening\n[00:05.00]New second line\n[00:12.00]New third line", ""))
	settled(tt)
	if a.lyricTiming.Peek() != nil || a.pl.LyricOffsetKey() == key || a.pl.LyricOffset() != 0 || !tt.HasText("New second line") {
		t.Fatal("the new version retained the timing panel, old timestamp, or old text")
	}
	chooseTimingMenu(t, tt)
	a.pl.Cue([]music.Track{song("other", "Other song")})
	a.pl.SetLyrics(original)
	settled(tt)
	if a.lyricTiming.Peek() != nil || a.pl.LyricOffset() != 0 {
		t.Fatal("the new track inherited another song's timing")
	}
	a.pl.Cue([]music.Track{track})
	a.pl.SetLyrics(original)
	if a.pl.LyricOffset() != 100*time.Millisecond {
		t.Fatalf("restored version has offset %v", a.pl.LyricOffset())
	}
}

type failingTimingStore struct{ player.LyricOffsetStore }

func (failingTimingStore) Set(string, time.Duration) error { return errors.New("disk unavailable") }

// A failed timing save restores the previously saved timeline and displays an error.
func TestLyricTimingSaveFailure(t *testing.T) {
	a := timingTestApp()
	a.pl.SetLyricOffsetStore(failingTimingStore{newLyricOffsetStore(filepath.Join(t.TempDir(), "timing.json"))})
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	chooseTimingMenu(t, tt)
	tt.Key(ui.Shift, ui.KeyRight)
	if a.pl.LyricOffset() != 0 || a.lyricAt != 1 || !tt.HasText(T("Couldn't save lyric timing.")) {
		t.Fatal("failed save did not preserve paused lyrics and report the error")
	}
}

// Stage, the notch and MCP read the same paused preview, and the panel leaves Stage selected.
func TestLyricTimingAcrossSurfaces(t *testing.T) {
	a := timingTestApp()
	a.settings.Notch, a.settings.NotchLyrics = true, true
	n := &notch{a: a, w0: 220, h0: 38, real: true, winW: notchWindowW, winH: notchWindowH}
	a.notch = n
	a.npPane.Set(paneStage)
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.MoveTo(ui.Point{X: 580, Y: 380})
	settled(tt)
	nt := ui.NewTester(n.view, n.winW, n.winH)
	chooseTimingMenu(t, tt)
	tt.Key(ui.Shift, ui.KeyRight)
	settled(tt)
	settled(nt)
	if a.npPane.Peek() != paneStage || !tt.HasText("And everyone stops to look") || tt.HasText("Everyone stops") {
		t.Fatalf("Stage did not change to the preceding line, showing %q", tt.Texts())
	}
	notchLyricVisible(t, nt, "The sky goes green at the edges", true)
	a.postFn = func(fn func()) { fn() }
	call := &agentCall{a: a, ctx: context.Background()}
	out, err := call.getLyrics([]byte(`{}`))
	if err != nil || !strings.Contains(out.(string), "▶ [0:02] The sky goes green at the edges") {
		t.Fatalf("current lyric query: %v, %v", out, err)
	}
}

// Podcast captions retain their click-to-seek behavior and never offer timing changes.
func TestLyricTimingLeavesCaptionsAlone(t *testing.T) {
	a := captionsTestApp(t, true)
	segments := []speech.Segment{{Start: 12 * time.Second, End: 16 * time.Second, Text: "Podcast caption line"}}
	a.captions.program = testEpisode
	a.captions.tr = &transcript{Model: speech.ModelName, Segments: segments, Spans: []span{{0, 20 * time.Second}}}
	a.captions.lines = speech.Lines(segments)
	a.pl.SetLyrics(lyrics.Build("[00:12.00]Podcast caption line", ""))
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	if err := tt.Click(T("More")); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), T("Adjust Lyric Timing…")) {
		t.Fatal("podcast More menu offered timing")
	}
	tt.CloseMenu()
	bounds, ok := tt.Find(segments[0].Text)
	if !ok {
		t.Fatal("the caption is unavailable")
	}
	tt.RightClickAt(bounds.Center())
	if slices.Contains(tt.Menu(), T("Align This Line to Now")) {
		t.Fatal("podcast caption offered timing alignment")
	}
	if err := tt.Click(segments[0].Text); err != nil {
		t.Fatal(err)
	}
	if a.pl.Position() != segments[0].Start {
		t.Fatalf("caption sought to %v", a.pl.Position())
	}
}

// With MM_FRAMES set, compares timing with normal Now Playing, in split and Stage layouts at both sizes.
func TestLyricTimingFrames(t *testing.T) {
	dir := framesDir(t)
	language := i18n.Language()
	defer i18n.SetLanguage(language)
	for _, frame := range []struct {
		name, language string
		w, h           float32
		pane           int
		position       time.Duration
		offset         time.Duration
		translation    bool
		comments       bool
	}{
		{"lyric-timing-split-zh.png", i18n.Chinese, 1180, 780, paneLyrics, 10800 * time.Millisecond, 0, true, true},
		{"lyric-timing-minimum.png", i18n.English, 880, 580, paneLyrics, 17400 * time.Millisecond, 1237 * time.Millisecond, false, false},
		{"lyric-timing-stage-zh.png", i18n.Chinese, 1180, 780, paneStage, 17400 * time.Millisecond, -1237 * time.Millisecond, true, true},
		{"lyric-timing-stage-minimum.png", i18n.English, 880, 580, paneStage, 18400 * time.Millisecond, 0, false, false},
	} {
		i18n.SetLanguage(frame.language)
		a := newTestApp()
		a.settings.LyricFallback = false
		tracks := framesTracks(a)
		tracks[0].Name = "天边的微光"
		tracks[0].Artists = []music.Artist{{ID: "1", Name: "北岸乐队"}}
		tracks[0].Album.Name = "漫长的北方之夜"
		a.pl.Cue(tracks)
		translation := ""
		if frame.translation {
			translation = "[00:04.00]The sky goes green at the edges\n[00:09.00]And everyone stops to look\n[00:14.00]Nobody says a word\n[00:19.00]Nobody needs to\n[00:24.00]We stand out on the ice\n[00:29.00]Until the light goes home"
		}
		a.pl.SetLyrics(lyrics.Build(
			"[00:04.00]天边泛起微微绿光\n[00:09.00]每个人都停下脚步\n[00:14.00]没有人说一句话\n[00:19.00]此刻已经无需言语\n[00:24.00]我们站在安静的冰原\n[00:29.00]直到光芒慢慢归去",
			translation,
		))
		a.pl.Hold(frame.position)
		// Preloaded local comments give the normal tabs a realistic count without a request.
		a.comments.track = tracks[0].Source + "\x00" + tracks[0].ID
		a.comments.lib, a.comments.id, a.comments.loaded = a.library, tracks[0].ID, true
		if frame.comments {
			a.comments.total = 128
			a.comments.list = []music.Comment{
				{ID: "1", Author: "晚风", Text: "像在冬夜里，听见远处有人轻轻唱歌。", Likes: 520},
				{ID: "2", Author: "海边散步", Text: "这段旋律陪我走过了很长的路。", Likes: 128},
			}
		}
		a.nowPlaying.Set(true)
		a.npPane.Set(frame.pane)
		tt := ui.NewTester(a.view, frame.w, frame.h)
		tt.SetDark(true)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.MoveTo(ui.Point{X: frame.w / 2, Y: frame.h / 2})
		settled(tt)
		if frame.name == "lyric-timing-split-zh.png" {
			saveFrame(t, dir, "lyric-timing-baseline-zh.png", tt.Image())
		}
		a.openLyricTiming(a.pl.LyricOffsetKey())
		a.updateLyricTiming(a.lyricTiming.Peek(), frame.offset.Seconds(), true)
		settled(tt)
		saveFrame(t, dir, frame.name, tt.Image())
		if frame.name == "lyric-timing-split-zh.png" {
			tt.MoveTo(ui.Point{X: -20, Y: -20})
			settled(tt)
			saveFrame(t, dir, "lyric-timing-split-zh-pointer-out.png", tt.Image())
		}
		if frame.pane == paneLyrics {
			line, dy := "每个人都停下脚步", float32(-42)
			if !frame.translation {
				line, dy = "没有人说一句话", 20
			}
			point := lyricTimingRowCenter(t, tt, line)
			to := ui.Point{X: point.X, Y: point.Y + dy}
			tt.PressButton(point, 0, 1)
			tt.MoveTo(to)
			settled(tt)
			saveFrame(t, dir, strings.TrimSuffix(frame.name, ".png")+"-drag.png", tt.Image())
			tt.ReleaseButton(to, 0)
		}
	}
}
