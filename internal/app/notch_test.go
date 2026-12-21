package app

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// The notch, turned off, shows itself as the first song plays, and only
// then; its button keeps it on.
func TestNotchGreetsOnce(t *testing.T) {
	macOnly(t)
	a := newTestApp()
	n := &notch{a: a, w0: 200, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{{ID: "7", Name: "宝船", Duration: 200000}})
	a.syncWindows()
	if n.hello {
		t.Fatal("greeted before the song played")
	}
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	a.syncWindows()
	if !n.hello || !a.settings.NotchGreeted {
		t.Fatal("did not greet as the song played")
	}

	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Turn On the Notch Player"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}

	// Turned off again, it does not greet the next song.
	a.settings.Notch = false
	a.pl.Cue([]music.Track{{ID: "8", Name: "下一首", Duration: 200000}})
	a.pl.Attach(out)
	a.syncWindows()
	if n.hello {
		t.Error("greeted twice")
	}
}

// The pointer resting on the greeting leaves it as it is, so its button can
// be clicked. It used to open the player, which hid the button, and leaving
// brought it back only to open again as the pointer came back to it.
func TestNotchGreetingKeptUnderPointer(t *testing.T) {
	macOnly(t)
	a := newTestApp()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{{ID: "7", Name: "宝船", Duration: 200000}})
	n.greet()
	if !n.hello {
		t.Fatal("did not greet")
	}

	defer func(f func() mygo.Point) { cursorPoint = f }(cursorPoint)
	cursorPoint = func() mygo.Point {
		return mygo.Point{X: int(n.screenX + n.winW/2 + 120), Y: int(n.screenY + n.h0 + 28)}
	}
	n.poll()
	n.enteredAt = n.lastInside.Add(-time.Second) // as if it had rested there
	n.poll()
	if n.open {
		t.Fatal("opened the player over the greeting")
	}

	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Turn On the Notch Player"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}
}

// With MM_FRAMES set, saves the notch as it greets, growing and grown.
func TestFirstUseFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := newTestApp()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{{ID: "7", Name: "NAINAINAI", Artists: []music.Artist{{Name: "ATARASHII GAKKO!"}}, Duration: 193877}})
	main := ui.NewTester(a.view, 1200, 800) // for the app's colors
	main.Frame()
	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Frame()
	n.greet()
	for _, ms := range []int{120, 600} {
		tt.Advance(time.Duration(ms) * time.Millisecond)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("notch-hello-%d.png", ms), tt.Image())
	}
}

const (
	notchCurrentSample = "此刻星光落在你肩上"
	notchNextSample    = "下一句陪你走到天亮"
	notchLaterSample   = "远处的海风送来回响"
)

func notchLyricsFixture() (*app, *notch, *ui.Tester) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchLyrics = true, true
	n := &notch{a: a, w0: 185, h0: 32, real: true, winW: notchWindowW, winH: notchWindowH}
	a.notch = n
	tr := song("notch-lyrics", "星光与海风", "清风乐队")
	tr.Album = framesTracks(a)[0].Album
	a.pl.Cue([]music.Track{tr})
	lines := []lyrics.Line{
		{At: 0, End: time.Second, Text: "作词：清风"},
		{At: time.Second, End: 2 * time.Second, Text: "  "},
		{At: 10 * time.Second, End: 20 * time.Second, Text: notchCurrentSample},
		{At: 20 * time.Second, End: 30 * time.Second, Text: notchNextSample},
		{At: 40 * time.Second, End: 50 * time.Second, Text: notchLaterSample},
	}
	for i := range lines {
		lines[i].Words = lyrics.SpreadWords(lines[i].Text, lines[i].At, lines[i].End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(12 * time.Second)
	main := ui.NewTester(a.view, 1200, 800)
	main.Frame()
	tt := ui.NewTester(n.view, n.winW, n.winH)
	settled(tt)
	return a, n, tt
}

func notchLyricVisible(t *testing.T, tt *ui.Tester, text string, want bool) {
	t.Helper()
	_, got := tt.AccessByRole(ui.RoleText, text)
	if got != want {
		t.Fatalf("lyric %q visible %v, want %v", text, got, want)
	}
}

// Lyrics follow seeks and same-count replacement without reopening the player.
// Geometry changes model display switches without touching system settings.
func TestNotchLyricsStateAndGeometry(t *testing.T) {
	a, n, tt := notchLyricsFixture()
	notchLyricVisible(t, tt, notchCurrentSample, true)
	notchLyricVisible(t, tt, notchNextSample, false)
	if _, h := n.target(); h != 32+notchCompactLyricH {
		t.Fatalf("real compact height %v", h)
	}

	n.open = true
	n.bump()
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, true)
	notchLyricVisible(t, tt, notchNextSample, true)
	if w, h := n.target(); w != notchOpenW || h != 32+178+notchExpandedLyricH {
		t.Fatalf("expanded size %v x %v", w, h)
	}
	a.pl.Seek(22 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, false)
	notchLyricVisible(t, tt, notchNextSample, true)
	notchLyricVisible(t, tt, notchLaterSample, true)
	a.pl.Seek(12 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, true)

	lines, _ := a.pl.Lyrics()
	replacement := append([]lyrics.Line(nil), lines...)
	replacement[2].Text = "换一首心事仍有星光"
	replacement[2].Words = lyrics.SpreadWords(replacement[2].Text, replacement[2].At, replacement[2].End)
	a.pl.SetLyrics(replacement)
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, false)
	notchLyricVisible(t, tt, replacement[2].Text, true)

	// Credits, blank lines and a long instrumental gap show no lyric panel.
	for _, pos := range []time.Duration{0, 1500 * time.Millisecond, 35 * time.Second} {
		a.pl.Seek(pos)
		settled(tt)
		notchLyricVisible(t, tt, "作词：清风", false)
		notchLyricVisible(t, tt, "  ", false)
		notchLyricVisible(t, tt, replacement[2].Text, false)
		if _, h := n.target(); h != n.h0+178 {
			t.Fatalf("silent expanded height at %v: %v", pos, h)
		}
	}
	a.pl.Seek(12 * time.Second)
	n.open = false
	n.bump()
	a.settings.NotchActivity = false
	bump(a.settingsRev)
	settled(tt)
	if w, h := n.target(); w != 185 || h != 32+notchCompactLyricH {
		t.Fatalf("lyrics without activity: %v x %v", w, h)
	}
	notchLyricVisible(t, tt, replacement[2].Text, true)

	// External primary, clamshell, scaled menu bar and built-in primary again.
	for _, g := range []struct {
		w, h float32
		real bool
	}{{200, 24, false}, {200, 32, false}, {185, 38, true}, {185, 32, true}} {
		n.setGeometry(g.w, g.h, g.real)
		a.settings.NotchVirtual = true
		bump(a.settingsRev)
		settled(tt)
		wantH := g.h
		if g.real {
			wantH += notchCompactLyricH
		}
		if _, h := n.target(); h != wantH {
			t.Fatalf("display %+v: height %v, want %v", g, h, wantH)
		}
		notchLyricVisible(t, tt, replacement[2].Text, true)
		if !g.real {
			a.settings.NotchVirtual = false
			bump(a.settingsRev)
			settled(tt)
			if w, h := n.target(); w != 0 || h != 0 {
				t.Fatalf("hidden external size %v x %v", w, h)
			}
			notchLyricVisible(t, tt, replacement[2].Text, false)
		}
	}
	a.pl.SetLyrics(nil)
	settled(tt)
	notchLyricVisible(t, tt, replacement[2].Text, false)
	if _, h := n.target(); h != n.h0 {
		t.Fatalf("cleared compact height %v", h)
	}
}

// The child preference is saved immediately and survives a disabled master.
func TestNotchLyricsSetting(t *testing.T) {
	a := lyricTestApp(t)
	a.settings.LyricFallback = false
	a.settings.Notch = true
	a.notch = &notch{a: a}
	a.settingsPage.Set("notch")
	tt := ui.NewTester(a.settingsView, 780, 800)
	settled(tt)
	for _, want := range []bool{true, false, true} {
		clickSettingRole(t, tt, ui.RoleSwitch, T("Show Scrolling Lyrics"))
		tt.Frame()
		if a.settings.NotchLyrics != want || loadSettings().NotchLyrics != want {
			t.Fatalf("toggle not applied and persisted: want %v", want)
		}
	}
	clickSettingRole(t, tt, ui.RoleSwitch, T("Show the Notch Player"))
	tt.Frame()
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, T("Show Scrolling Lyrics")); !ok || !sw.Disabled {
		t.Fatal("lyrics switch not disabled with the master")
	}
	clickSettingRole(t, tt, ui.RoleSwitch, T("Show Scrolling Lyrics"))
	tt.Frame()
	if got := loadSettings(); !got.NotchLyrics || got.Notch {
		t.Fatal("disabled switch changed the preserved preference")
	}
	clickSettingRole(t, tt, ui.RoleSwitch, T("Show the Notch Player"))
	tt.Frame()
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, T("Show Scrolling Lyrics")); !ok || sw.Disabled || !a.settings.NotchLyrics {
		t.Fatal("master did not restore the enabled saved preference")
	}
}

// MM_FRAMES captures real and virtual geometry, next-line preview, long lines,
// replacement, seek, idle and the Chinese settings page without changing displays.
func TestNotchLyricsFrames(t *testing.T) {
	dir := framesDir(t)
	was := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(was)
	a, n, tt := notchLyricsFixture()
	capture := func(name string) {
		settled(tt)
		saveFrame(t, dir, "notch-lyrics-"+name+".png", tt.Image())
	}
	capture("real-collapsed")
	n.open = true
	n.bump()
	capture("expanded")
	a.pl.Seek(22 * time.Second)
	capture("seek")
	a.pl.Seek(12 * time.Second)
	lines, _ := a.pl.Lyrics()
	replacement := append([]lyrics.Line(nil), lines...)
	replacement[2].Text = "此刻星光落在你肩上，穿过城市与山海，陪你慢慢走向遥远又明亮的天边"
	replacement[2].Words = lyrics.SpreadWords(replacement[2].Text, replacement[2].At, replacement[2].End)
	a.pl.SetLyrics(replacement)
	a.pl.Seek(13 * time.Second)
	capture("expanded-long-replacement")
	n.open = false
	n.bump()
	capture("real-long")
	a.pl.SetLyrics(lines)
	a.settings.NotchActivity = false
	bump(a.settingsRev)
	capture("activity-off")
	a.settings.NotchActivity = true
	a.settings.NotchVirtual = true
	bump(a.settingsRev)
	for _, h := range []float32{24, 32} {
		n.setGeometry(200, h, false)
		capture(fmt.Sprintf("external-%d", int(h)))
	}
	a.settings.NotchVirtual = false
	bump(a.settingsRev)
	capture("external-hidden")
	n.setGeometry(185, 32, true)
	a.pl.Seek(35 * time.Second)
	capture("instrumental")
	a.pl.SetLyrics(nil)
	capture("no-lyrics")
	idle := newTestApp()
	idle.settings.Notch, idle.settings.NotchLyrics = true, true
	idleNotch := &notch{a: idle, w0: 185, h0: 32, real: true, winW: notchWindowW, winH: notchWindowH, open: true}
	idle.notch = idleNotch
	idleView := ui.NewTester(idleNotch.view, idleNotch.winW, idleNotch.winH)
	settled(idleView)
	saveFrame(t, dir, "notch-lyrics-idle.png", idleView.Image())
	a.settingsPage.Set("notch")
	settings := ui.NewTester(a.settingsView, 780, 640)
	settled(settings)
	saveFrame(t, dir, "notch-lyrics-settings.png", settings.Image())
}

// macOnly skips a test of the greeting, which only macOS shows: the notch
// is a Mac's.
func macOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("the notch greets only on macOS")
	}
}
