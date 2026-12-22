package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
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
	return notchLyricsFixtureWithCover(nil)
}

func notchLyricsFixtureWithCover(art *artwork) (*app, *notch, *ui.Tester) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchLyrics, a.settings.NotchActivity = true, true, true
	n := &notch{a: a, w0: 220, h0: 38, real: true, winW: notchWindowW, winH: notchWindowH}
	a.notch = n
	tr := song("notch-lyrics", "星光与海风", "清风乐队")
	if art == nil {
		tr.Album = framesTracks(a)[0].Album
	} else {
		tr.ID = "notch-motion"
		tr.Album.ImageURL = "cover:notch-motion"
		for _, px := range []int{120, 240} {
			a.art.add(sized(tr.Album.ImageURL, px), art)
		}
	}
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

func notchLyricBounds(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	node, ok := tt.AccessByRole(ui.RoleText, text)
	if !ok || node.Bounds.W <= 0 || node.Bounds.H <= 0 {
		t.Fatalf("lyric %q has no visible bounds: %+v", text, node.Bounds)
	}
	return node.Bounds
}

func notchLyricPairBelowHousing(t *testing.T, tt *ui.Tester, currentText, nextText string, housingH float32) {
	t.Helper()
	current := notchLyricBounds(t, tt, currentText)
	next := notchLyricBounds(t, tt, nextText)
	if current.Y < housingH+notchCompactLyricGap || next.Y < housingH+notchCompactLyricGap {
		t.Fatalf("lyrics overlap the housing: current %+v, next %+v", current, next)
	}
	if next.Y < current.Y+current.H {
		t.Fatalf("preview overlaps the current line: current %+v, next %+v", current, next)
	}
	panelH := housingH + notchCompactLyricH + notchCompactPreviewH
	if current.Y+current.H > panelH || next.Y+next.H > panelH {
		t.Fatalf("lyrics extend below the panel: current %+v, next %+v", current, next)
	}
}

// Lyrics follow seeks and same-count replacement without reopening the player.
// Geometry changes model display switches without touching system settings.
func TestNotchLyricsStateAndGeometry(t *testing.T) {
	a, n, tt := notchLyricsFixture()
	notchLyricPairBelowHousing(t, tt, notchCurrentSample, notchNextSample, 38)
	compactH := float32(38 + notchCompactLyricH + notchCompactPreviewH)
	if w, h := n.target(); w <= n.w0 || h != compactH {
		t.Fatalf("real compact size %v x %v", w, h)
	}

	// The lower edge of the preview belongs to the hover target too.
	pt := mygo.Point{X: int(n.screenX + n.winW/2), Y: int(n.screenY + compactH - 1)}
	now := time.Unix(1, 0)
	n.pollAt(pt, now)
	if n.lastInside.IsZero() || n.passing || n.open {
		t.Fatal("the compact preview passed clicks through or opened before the dwell")
	}
	for elapsed := 50 * time.Millisecond; !n.open && elapsed <= time.Second; elapsed += 50 * time.Millisecond {
		n.pollAt(pt, now.Add(elapsed))
	}
	if !n.open {
		t.Fatal("resting at the lower preview edge did not open the notch")
	}

	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, true)
	notchLyricVisible(t, tt, notchNextSample, true)
	if w, h := n.target(); w != notchOpenW || h != 38+178+notchExpandedLyricH {
		t.Fatalf("expanded size %v x %v", w, h)
	}
	a.pl.Seek(22 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, false)
	notchLyricVisible(t, tt, notchNextSample, true)
	notchLyricVisible(t, tt, notchLaterSample, true)
	a.pl.Seek(42 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchNextSample, false)
	notchLyricVisible(t, tt, notchLaterSample, true)
	a.pl.Seek(12 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, true)
	notchLyricVisible(t, tt, notchNextSample, true)
	notchLyricVisible(t, tt, notchLaterSample, false)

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
	if w, h := n.target(); w != 220 || h != compactH {
		t.Fatalf("lyrics without activity: %v x %v", w, h)
	}
	notchLyricPairBelowHousing(t, tt, replacement[2].Text, notchNextSample, 38)
	a.pl.Seek(42 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, replacement[2].Text, false)
	notchLyricVisible(t, tt, notchNextSample, false)
	last := notchLyricBounds(t, tt, notchLaterSample)
	if last.Y < 38+notchCompactLyricGap || last.Y+last.H > 38+notchCompactLyricH {
		t.Fatalf("last physical lyric is outside the panel below the housing: %+v", last)
	}
	if _, h := n.target(); h != 38+notchCompactLyricH {
		t.Fatalf("last physical lyric reserves preview: %v", h)
	}
	a.pl.Seek(12 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchLaterSample, false)
	notchLyricVisible(t, tt, notchNextSample, true)

	// External primary, clamshell, scaled menu bar and built-in primary again.
	for _, g := range []struct {
		w, h float32
		real bool
	}{{200, 24, false}, {200, 30, false}, {220, 38, true}, {185, 32, true}} {
		n.setGeometry(g.w, g.h, g.real)
		a.settings.NotchVirtual = true
		bump(a.settingsRev)
		settled(tt)
		wantH := g.h + notchCompactLyricH + notchCompactPreviewH
		if g.real {
			notchLyricPairBelowHousing(t, tt, replacement[2].Text, notchNextSample, g.h)
		} else {
			current := notchLyricBounds(t, tt, replacement[2].Text)
			next := notchLyricBounds(t, tt, notchNextSample)
			wantH = g.h + notchCompactPreviewH
			if current.Y+current.H > g.h || next.Y < g.h || next.Y+next.H > wantH {
				t.Fatalf("display %+v: current %+v, next %+v", g, current, next)
			}
		}
		if _, h := n.target(); h != wantH {
			t.Fatalf("display %+v: height %v, want %v", g, h, wantH)
		}
		if !g.real {
			a.settings.NotchVirtual = false
			bump(a.settingsRev)
			settled(tt)
			if w, h := n.target(); w != 0 || h != 0 {
				t.Fatalf("hidden external size %v x %v", w, h)
			}
			notchLyricVisible(t, tt, replacement[2].Text, false)
			notchLyricVisible(t, tt, notchNextSample, false)
		}
	}
	a.pl.SetLyrics(nil)
	settled(tt)
	notchLyricVisible(t, tt, replacement[2].Text, false)
	notchLyricVisible(t, tt, notchNextSample, false)
	if _, h := n.target(); h != n.h0 {
		t.Fatalf("cleared compact height %v", h)
	}
}

// The cover, lyrics and spectrum stay clear of one another and the camera
// while opening, reversing before arrival and returning to the first layout.
func TestNotchSharedElementsTransition(t *testing.T) {
	for _, real := range []bool{true, false} {
		name := "built-in"
		if !real {
			name = "external"
		}
		t.Run(name, func(t *testing.T) {
			a, n, tt := notchLyricsFixture()
			if !real {
				n.setGeometry(200, 30, false)
				a.settings.NotchVirtual = true
				bump(a.settingsRev)
				settled(tt)
			}
			initial := notchSharedMeterFrame(t, tt, n, notchCurrentSample, notchNextSample, 1)
			var previous [4]ui.Rect
			step := func(count int) {
				t.Helper()
				for range count {
					// Advance includes a 16 ms frame, so each sample is 25 ms apart.
					tt.Advance(9 * time.Millisecond)
					previous = notchSharedMeterFrame(t, tt, n, notchCurrentSample, notchNextSample, 1)
				}
			}
			n.open = true
			n.bump()
			step(3)
			middle := previous
			n.open = false
			n.bump()
			step(1)
			reversed := previous
			step(3)
			n.open = true
			n.bump()
			step(16)
			settled(tt)
			expanded := notchSharedMeterFrame(t, tt, n, notchCurrentSample, notchNextSample, 1)
			for _, sample := range []ui.Rect{middle[3], reversed[3]} {
				if sample.W <= min(initial[3].W, expanded[3].W) || sample.W >= max(initial[3].W, expanded[3].W) ||
					sample.H <= min(initial[3].H, expanded[3].H) || sample.H >= max(initial[3].H, expanded[3].H) {
					t.Fatalf("spectrum geometry jumped during travel or reversal: compact %+v, sample %+v, expanded %+v", initial[3], sample, expanded[3])
				}
			}
			for i := range middle {
				for _, sample := range []ui.Rect{middle[i], reversed[i]} {
					if notchCentersDelta(initial[i], sample) < 0.5 || notchCentersDelta(expanded[i], sample) < 0.5 {
						t.Fatalf("shared element %d teleported to an endpoint during travel or reversal: compact %+v, sample %+v, expanded %+v", i, initial[i], sample, expanded[i])
					}
				}
			}
			if err := tt.Click(T("Open Now Playing")); err != nil {
				t.Fatal(err)
			}
			if !a.nowPlaying.Peek() {
				t.Fatal("expanded cover did not open Now Playing")
			}
			a.nowPlaying.Set(false)
			n.open = false
			n.bump()
			step(24)
			settled(tt)
			closed := notchSharedMeterFrame(t, tt, n, notchCurrentSample, notchNextSample, 1)
			for i := range closed {
				if notchBoundsDelta(initial[i], closed[i]) > 0.5 {
					t.Fatalf("shared element %d did not return: %+v -> %+v", i, initial[i], closed[i])
				}
			}

			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			n.open = true
			n.bump()
			tt.Frame()
			notchSharedMeterFrame(t, tt, n, notchCurrentSample, notchNextSample, 1)
			n.open = false
			n.bump()
			tt.Frame()
			notchSharedMeterFrame(t, tt, n, notchCurrentSample, notchNextSample, 1)
			tt.SetPreferences(ui.Preferences{})

			// A song change during travel replaces both lines without retaining
			// the old pair. Clearing lyrics and hiding activity must also work
			// through an open/close cycle, not just at an endpoint.
			n.open = true
			n.bump()
			tt.Advance(59 * time.Millisecond)
			tr := song("notch-replacement", "海风的另一面", "清风乐队")
			tr.Album = a.pl.Current().Album
			a.pl.Cue([]music.Track{tr})
			a.pl.SetLyrics([]lyrics.Line{
				{At: 10 * time.Second, End: 20 * time.Second, Text: "新歌把月色留在窗前"},
				{At: 20 * time.Second, End: 30 * time.Second, Text: "下一站还有温柔灯火"},
			})
			a.pl.Hold(12 * time.Second)
			for range 4 {
				tt.Advance(9 * time.Millisecond)
				notchSharedMeterFrame(t, tt, n, "新歌把月色留在窗前", "下一站还有温柔灯火", 1)
				notchLyricVisible(t, tt, notchCurrentSample, false)
				notchLyricVisible(t, tt, notchNextSample, false)
			}
			settled(tt)
			a.settings.NotchActivity = false
			bump(a.settingsRev)
			n.open = false
			n.bump()
			settled(tt)
			notchSharedFrame(t, tt, n, "新歌把月色留在窗前", "下一站还有温柔灯火", 0)
			n.open = true
			n.bump()
			for range 8 {
				tt.Advance(9 * time.Millisecond)
				notchSharedMeterFrame(t, tt, n, "新歌把月色留在窗前", "下一站还有温柔灯火", -1)
			}
			settled(tt)
			notchSharedMeterFrame(t, tt, n, "新歌把月色留在窗前", "下一站还有温柔灯火", 1)
			a.pl.SetLyrics(nil)
			n.open = false
			n.bump()
			for range 24 {
				tt.Advance(9 * time.Millisecond)
				notchLyricVisible(t, tt, "新歌把月色留在窗前", false)
				notchLyricVisible(t, tt, "下一站还有温柔灯火", false)
			}
			settled(tt)
			notchSharedFrame(t, tt, n, "", "", 0)
			n.open = true
			n.bump()
			for range 8 {
				tt.Advance(9 * time.Millisecond)
				notchSharedMeterFrame(t, tt, n, "", "", -1)
			}
			settled(tt)
			notchSharedMeterFrame(t, tt, n, "", "", 1)
		})
	}
}

// With activity off, the expanded spectrum fades at its destination instead
// of travelling from an invisible compact meter, even at spring boundaries.
func TestNotchSpectrumActivityOffFade(t *testing.T) {
	for _, inline := range []bool{false, true} {
		m := notchMotion{
			width: notchOpenW, height: 270, housing: 38,
			compactWidth: 220, lyrics: true, compactLyrics: true, inline: inline,
		}
		if inline {
			m.housing, m.compactWidth = 30, 200
		}
		line := notchLyricFrame{current: notchLyricLine{text: notchCurrentSample}, next: notchLyricLine{text: notchNextSample}}
		m.progress = 1
		destination := m.levels(m.lyricLayout(line))
		if destination.opacity <= 0 {
			t.Fatalf("expanded spectrum disappeared with activity off, inline=%v", inline)
		}
		for _, progress := range []float32{0, 0.001, 0.02, 0.25, 0.5, 0.75, 0.98, 0.999, 1, 0.75, 0.25, 0} {
			m.progress = progress
			layout := m.lyricLayout(line)
			meter := m.levels(layout)
			if notchBoundsDelta(meter.bounds, destination.bounds) > 0.001 || meter.morph != destination.morph {
				t.Fatalf("activity-off spectrum moved at progress %v, inline=%v: %+v -> %+v", progress, inline, destination, meter)
			}
			if progress == 0 && meter.opacity != 0 {
				t.Fatalf("activity-off spectrum remained in compact layout, inline=%v: %+v", inline, meter)
			}
			if meter.opacity > 0 && notchBoundsOverlap(meter.bounds, layout.bounds) {
				t.Fatalf("activity-off spectrum overlaps lyrics at progress %v, inline=%v: %+v, %+v", progress, inline, meter.bounds, layout.bounds)
			}
		}
	}
}

// notchSharedMeterFrame uses production spectrum geometry with the real spring
// and checks it against committed cover and lyric bounds. The decorative meter
// deliberately has no accessibility label or test-only production handle.
func notchSharedMeterFrame(t *testing.T, tt *ui.Tester, n *notch, current, next string, cover int) [4]ui.Rect {
	t.Helper()
	shared := notchSharedFrame(t, tt, n, current, next, cover)
	bounds := [4]ui.Rect{shared[0], shared[1], shared[2]}
	s := &n.a.settings
	compact := s.Notch && (n.real || s.NotchVirtual)
	m := notchMotion{
		progress: notchProgress(n.openness.Peek()), width: n.width.Peek(), height: n.height.Peek(), housing: n.h0,
		compactWidth: notchCompactWidth(n.w0, n.h0, compact && s.NotchActivity),
		activity:     compact && s.NotchActivity, lyrics: s.Notch && s.NotchLyrics && !n.hello,
		compactLyrics: compact && s.NotchLyrics && !n.hello, inline: !n.real && !n.belowMenu,
	}
	meter := m.levels(m.lyricLayout(n.lyricFrame.Peek()))
	if m.activity {
		switch m.progress {
		case 0:
			if meter.morph != 0 {
				t.Fatalf("compact spectrum did not return to four bars: %+v", meter)
			}
		case 1:
			if meter.morph != 1 {
				t.Fatalf("expanded spectrum did not reach five bars: %+v", meter)
			}
		default:
			if meter.morph <= 0 || meter.morph >= 1 {
				t.Fatalf("spectrum bar geometry jumped to an endpoint during travel: %+v", meter)
			}
		}
	}
	if meter.opacity <= 0 {
		if m.activity {
			t.Fatalf("shared spectrum disappeared during travel at progress %v", m.progress)
		}
		return bounds
	}
	r := meter.bounds
	r.X += n.winW / 2
	bounds[3] = r
	panel := ui.Rect{X: (n.winW - m.width) / 2, W: m.width, H: m.height}
	camera := ui.Rect{X: (n.winW - n.w0) / 2, W: n.w0, H: n.h0}
	if r.X < panel.X-1 || r.X+r.W > panel.X+panel.W+1 || r.Y < -1 || r.Y+r.H > panel.H+1 {
		t.Fatalf("shared spectrum extends outside the body: %+v, body %+v", r, panel)
	}
	if n.real && notchBoundsOverlap(r, camera) {
		t.Fatalf("shared spectrum overlaps the camera: %+v, camera %+v", r, camera)
	}
	for _, other := range shared {
		if other.W > 0 && other.H > 0 && notchBoundsOverlap(r, other) {
			t.Fatalf("shared spectrum overlaps cover or lyrics: %+v, shared %+v", r, other)
		}
	}
	for _, node := range tt.AccessAll() {
		if node.Role != ui.RoleButton || node.Name == T("Open Now Playing") || node.Offscreen || node.Bounds.W <= 0 || node.Bounds.H <= 0 {
			continue
		}
		if notchBoundsOverlap(r, node.Bounds) {
			t.Fatalf("shared spectrum overlaps visible button %q: %+v, button %+v", node.Name, r, node.Bounds)
		}
	}
	return bounds
}

// notchSharedFrame reads committed geometry, not a second model of the
// animation. One accessible instance of each visible item catches crossfades
// between duplicate compact and expanded trees. A cover count of -1 permits
// its expanded-only appearance while activity is disabled.
func notchSharedFrame(t *testing.T, tt *ui.Tester, n *notch, current, next string, cover int) [3]ui.Rect {
	t.Helper()
	var bounds [3]ui.Rect
	var counts [3]int
	labels := [3]string{T("Open Now Playing"), current, next}
	nodes := tt.AccessAll()
	for _, node := range nodes {
		if node.Offscreen || node.Bounds.W <= 0 || node.Bounds.H <= 0 {
			continue
		}
		for i, label := range labels {
			role := ui.RoleText
			if i == 0 {
				role = ui.RoleButton
			}
			if label != "" && node.Role == role && node.Name == label {
				counts[i]++
				bounds[i] = node.Bounds
			}
		}
	}
	panel := ui.Rect{X: (n.winW - n.width.Peek()) / 2, W: n.width.Peek(), H: n.height.Peek()}
	camera := ui.Rect{X: (n.winW - n.w0) / 2, W: n.w0, H: n.h0}
	for i, r := range bounds {
		wantCount := 0
		if labels[i] != "" {
			wantCount = 1
		}
		if i == 0 {
			wantCount = cover
		}
		if counts[i] > 1 || wantCount >= 0 && counts[i] != wantCount {
			t.Fatalf("shared element %q has %d visible instances, want %d (-1 permits either)", labels[i], counts[i], wantCount)
		}
		if counts[i] == 0 {
			continue
		}
		if r.X < panel.X-1 || r.X+r.W > panel.X+panel.W+1 || r.Y < -1 || r.Y+r.H > panel.H+1 {
			t.Fatalf("shared element %q extends outside the body: %+v, body %+v", labels[i], r, panel)
		}
		if n.real && notchBoundsOverlap(r, camera) {
			t.Fatalf("shared element %q overlaps the camera: %+v, camera %+v", labels[i], r, camera)
		}
	}
	for i := range bounds {
		for j := i + 1; j < len(bounds); j++ {
			if counts[i] > 0 && counts[j] > 0 && notchBoundsOverlap(bounds[i], bounds[j]) {
				t.Fatalf("shared elements overlap: %q %+v, %q %+v", labels[i], bounds[i], labels[j], bounds[j])
			}
		}
	}
	tr := n.a.pl.Current()
	for _, node := range nodes {
		if node.Offscreen || node.Bounds.W <= 0 || node.Bounds.H <= 0 {
			continue
		}
		accessory := node.Role == ui.RoleButton
		if tr != nil {
			accessory = accessory || node.Name == tr.Name
			for _, artist := range tr.Artists {
				accessory = accessory || node.Name == artist.Name
			}
		}
		for i := 1; i < len(bounds); i++ {
			if accessory && counts[i] > 0 && notchBoundsOverlap(node.Bounds, bounds[i]) {
				t.Fatalf("accessory %q %+v overlaps lyric %q %+v", node.Name, node.Bounds, labels[i], bounds[i])
			}
		}
	}
	return bounds
}

func notchBoundsOverlap(a, b ui.Rect) bool {
	// Ignore only float32 rounding at touching edges, not visible overlap.
	const epsilon = 0.001
	return min(a.X+a.W, b.X+b.W)-max(a.X, b.X) > epsilon &&
		min(a.Y+a.H, b.Y+b.H)-max(a.Y, b.Y) > epsilon
}

func notchCentersDelta(a, b ui.Rect) float64 {
	return max(math.Abs(float64(a.X+a.W/2-b.X-b.W/2)), math.Abs(float64(a.Y+a.H/2-b.Y-b.H/2)))
}

func notchBoundsDelta(a, b ui.Rect) float64 {
	return max(math.Abs(float64(a.X-b.X)), math.Abs(float64(a.Y-b.Y)), math.Abs(float64(a.W-b.W)), math.Abs(float64(a.H-b.H)))
}

// An incomplete built-in snapshot keeps lyrics below the housing across a primary display switch.
func TestNotchIncompleteDisplayGeometry(t *testing.T) {
	a, n, tt := notchLyricsFixture()
	a.settings.NotchVirtual = true
	bump(a.settingsRev)
	n.applyDisplayGeometry(notchDisplayGeometry{id: 1, menuH: 38, builtin: true})
	settled(tt)
	notchLyricPairBelowHousing(t, tt, notchCurrentSample, notchNextSample, 38)
	compactH := float32(38 + notchCompactLyricH + notchCompactPreviewH)
	if _, h := n.target(); h != compactH {
		t.Fatalf("ambiguous built-in compact height %v", h)
	}
	a.pl.SetLyrics(nil)
	settled(tt)
	notchLyricVisible(t, tt, notchCurrentSample, false)
	notchLyricVisible(t, tt, notchNextSample, false)
	if _, h := n.target(); h != 38 {
		t.Fatalf("empty ambiguous layout grew below the menu band: %v", h)
	}

	n.applyDisplayGeometry(notchDisplayGeometry{id: 1, housingW: 220, housingH: 38, builtin: true})
	n.applyDisplayGeometry(notchDisplayGeometry{id: 2, menuH: 30, clear: true})
	if n.real || n.belowMenu || n.h0 != 30 {
		t.Fatal("physical measurements carried onto the external display")
	}
	n.applyDisplayGeometry(notchDisplayGeometry{id: 1, menuH: 30, builtin: true, clear: true})
	if !n.real || n.h0 < 38 {
		t.Fatal("the known housing was lost when AppKit reported empty geometry")
	}
	n.applyDisplayGeometry(notchDisplayGeometry{id: 3, menuH: 30, builtin: true, clear: true})
	a.settings.NotchVirtual = false
	bump(a.settingsRev)
	settled(tt)
	if w, h := n.target(); w != 0 || h != 0 {
		t.Fatalf("notchless built-in ignored the virtual setting: %v x %v", w, h)
	}
}

// The preview disappears on the last line, and the title takes the same slot when lyrics clear.
func TestNotchExternalLyricPreviewRetraction(t *testing.T) {
	a, n, tt := notchLyricsFixture()
	n.setGeometry(200, 30, false)
	a.settings.NotchVirtual = true
	bump(a.settingsRev)
	settled(tt)
	notchLyricBounds(t, tt, notchNextSample)
	a.pl.Seek(42 * time.Second)
	settled(tt)
	notchLyricVisible(t, tt, notchNextSample, false)
	if bounds := notchLyricBounds(t, tt, notchLaterSample); bounds.Y+bounds.H > 30 {
		t.Fatalf("last lyric is outside the menu bar: %+v", bounds)
	}
	if _, h := n.target(); h != 30 {
		t.Fatalf("last lyric reserves preview: %v", h)
	}
	a.pl.SetLyrics(nil)
	settled(tt)
	notchLyricVisible(t, tt, notchLaterSample, false)
	if bounds := notchLyricBounds(t, tt, a.pl.Current().Name); bounds.Y+bounds.H > 30 {
		t.Fatalf("track title is outside the menu bar: %+v", bounds)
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

// MM_FRAMES captures real and virtual transitions, next-line preview, long
// lines, replacement, seek, idle and settings without changing displays.
// MM_NOTCH_COVER also records a built-in open/hold/close/hold loop at 40 fps.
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
	transition := func(layout string) {
		capture(layout + "-collapsed")
		n.open = true
		n.bump()
		tt.Advance(34 * time.Millisecond)
		saveFrame(t, dir, "notch-lyrics-"+layout+"-expanding-early.png", tt.Image())
		tt.Advance(134 * time.Millisecond)
		saveFrame(t, dir, "notch-lyrics-"+layout+"-expanding-middle.png", tt.Image())
		capture(layout + "-expanded")
		n.open = false
		n.bump()
		tt.Advance(134 * time.Millisecond)
		saveFrame(t, dir, "notch-lyrics-"+layout+"-collapsing.png", tt.Image())
		capture(layout + "-collapsed-again")
	}
	transition("real")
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
	n.open = true
	n.bump()
	tt.Advance(84 * time.Millisecond)
	notchSharedFrame(t, tt, n, replacement[2].Text, notchNextSample, 1)
	saveFrame(t, dir, "notch-lyrics-real-long-expanding-middle.png", tt.Image())
	n.open = false
	n.bump()
	a.pl.SetLyrics(lines)
	a.settings.NotchActivity = false
	bump(a.settingsRev)
	transition("real-no-activity")
	a.pl.Seek(42 * time.Second)
	capture("real-last-line")
	a.pl.Seek(12 * time.Second)
	a.settings.NotchActivity = true
	a.settings.NotchVirtual = true
	bump(a.settingsRev)
	for _, h := range []float32{24, 30} {
		n.setGeometry(200, h, false)
		transition(fmt.Sprintf("external-%d", int(h)))
	}
	a.settings.NotchActivity = false
	bump(a.settingsRev)
	transition("external-no-activity")
	a.pl.Seek(42 * time.Second)
	capture("external-last-line")
	a.pl.Seek(12 * time.Second)
	a.settings.NotchVirtual = false
	bump(a.settingsRev)
	capture("external-hidden")
	n.setGeometry(220, 38, true)
	a.pl.Seek(35 * time.Second)
	capture("instrumental")
	a.pl.SetLyrics(nil)
	a.settings.NotchActivity = true
	bump(a.settingsRev)
	transition("real-no-lyrics")
	a.settings.NotchVirtual = true
	bump(a.settingsRev)
	n.setGeometry(200, 30, false)
	transition("external-no-lyrics")
	idle := newTestApp()
	idle.settings.Notch, idle.settings.NotchLyrics = true, true
	idleNotch := &notch{a: idle, w0: 220, h0: 38, real: true, winW: notchWindowW, winH: notchWindowH, open: true}
	idle.notch = idleNotch
	idleView := ui.NewTester(idleNotch.view, idleNotch.winW, idleNotch.winH)
	settled(idleView)
	saveFrame(t, dir, "notch-lyrics-idle.png", idleView.Image())
	a.settingsPage.Set("notch")
	settings := ui.NewTester(a.settingsView, 780, 640)
	settled(settings)
	saveFrame(t, dir, "notch-lyrics-settings.png", settings.Image())
	if os.Getenv("MM_NOTCH_COVER") != "" {
		notchMotionFrames(t, dir)
	}
}

// The loop uses the real view and its clock at native size. MM_NOTCH_COVER
// names a repository image supplied by the disposable preview command.
// Only this opt-in recorder supplies representative levels to the existing
// bar state: the held player fixture has no decoded audio spectrum.
func notchMotionFrames(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(os.Getenv("MM_NOTCH_COVER"))
	if err != nil {
		t.Fatal(err)
	}
	bmp, img, _, err := artOf(data, 240)
	if err != nil {
		t.Fatal(err)
	}
	_, n, tt := notchLyricsFixtureWithCover(&artwork{bmp: bmp, tint: dominantColor(img)})
	loopDir := filepath.Join(dir, "notch-loop")
	if err := os.MkdirAll(loopDir, 0o755); err != nil {
		t.Fatal(err)
	}
	frame := 0
	record := func(count int) {
		for range count {
			// The phase is the frame number, never the Tester's wall-clock
			// origin. The production draw path still smooths and paints bars.
			for band := range n.bars.h {
				phase := 2*math.Pi*float64(frame)/24 + float64(band)*0.18
				n.bars.h[band] = float32(0.58 + 0.26*math.Sin(phase) + 0.12*math.Sin(phase*0.5+1))
			}
			tt.Advance(9 * time.Millisecond) // 25 ms including its frame
			saveFrame(t, loopDir, fmt.Sprintf("frame-%03d.png", frame), tt.Image())
			frame++
		}
	}
	record(8)
	n.open = true
	n.bump()
	record(44) // 600 ms opening and 500 ms holding
	n.open = false
	n.bump()
	record(44) // 600 ms closing and 500 ms holding
}

// macOnly skips a test of the greeting, which only macOS shows: the notch
// is a Mac's.
func macOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("the notch greets only on macOS")
	}
}
