package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// A long line holds its opening, scrolls linearly, and stops on its tail.
func TestNotchMarqueeFollowsPlayback(t *testing.T) {
	line := notchLyricLine{singFrom: time.Second, singTo: 13 * time.Second}
	const overflow, width = 150, 100
	offset, lead, moving := notchMarqueePosition(line, line.singFrom, overflow, width, true, false)
	if offset != 0 || lead <= 0 || moving {
		t.Fatal("the opening hold should wake once without moving")
	}
	start := line.singFrom + lead
	sample := (line.singTo - start) / 4
	first, wait, moving := notchMarqueePosition(line, start+sample, overflow, width, true, false)
	if first <= 0 || first >= overflow || wait != 0 || !moving {
		t.Fatal("the long line should animate inside its singing interval")
	}
	second, _, _ := notchMarqueePosition(line, start+2*sample, overflow, width, true, false)
	if delta := second - 2*first; delta < -0.01 || delta > 0.01 {
		t.Fatal("the long line should advance the same distance in equal time")
	}
	paused, wait, moving := notchMarqueePosition(line, start+sample, overflow, width, false, false)
	if paused != first || wait != 0 || moving {
		t.Fatal("pausing should hold the same offset without scheduling a wake")
	}
	tail, wait, moving := notchMarqueePosition(line, line.singTo, overflow, width, true, false)
	if tail != overflow || wait != 0 || moving {
		t.Fatal("the tail should stay visible without scheduling another frame")
	}
}

// Reduced motion holds each page and reaches the last page during travel.
func TestNotchMarqueeReducedMotionPages(t *testing.T) {
	line := notchLyricLine{singFrom: time.Second, singTo: 13 * time.Second}
	const overflow, width = 50, 100
	_, lead, _ := notchMarqueePosition(line, line.singFrom, overflow, width, true, true)
	start := line.singFrom + lead
	offset, next, moving := notchMarqueePosition(line, start, overflow, width, true, true)
	if offset != 0 || next <= 0 || start+next >= line.singTo-notchMarqueeTail || moving {
		t.Fatalf("the opening page should hold and wake before the final hold, got offset %v and wait %v", offset, next)
	}
	held, remaining, moving := notchMarqueePosition(line, start+next/2, overflow, width, true, true)
	if held != offset || remaining <= 0 || remaining >= next || moving {
		t.Fatal("reduced motion should stay on one page between wakes")
	}
	paused, remaining, moving := notchMarqueePosition(line, start+next/2, overflow, width, false, true)
	if paused != held || remaining != 0 || moving {
		t.Fatal("the paused page should stay put without a wake")
	}
	tail, remaining, moving := notchMarqueePosition(line, start+next+time.Millisecond, overflow, width, true, true)
	if tail != overflow || remaining != 0 || moving {
		t.Fatal("the last page should appear before the tail hold and stop scheduling wakes")
	}
}

// Seeking within a paused line updates its visible playback position and invalidates the old drawing.
func TestNotchMarqueePausedSeek(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchLyrics = true, true
	a.settings.NotchActivity = false
	n := &notch{a: a, w0: 185, h0: 32, real: true, winW: notchWindowW, winH: notchWindowH}
	a.pl.Cue([]music.Track{{ID: "marquee", Name: "Evening", Duration: 24000}})
	const text = "Across the valley lights flicker, over the river and into the quiet evening"
	a.pl.SetLyrics([]lyrics.Line{{At: time.Second, End: 13 * time.Second, Text: text}})
	a.pl.Seek(10 * time.Second)
	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Frame()
	before := n.lyricFrame.Peek()
	if before.current.text != text || before.playing || before.position != 10*time.Second {
		t.Fatal("the notch did not show the paused position")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if n.lyricFrame.Peek().position != before.position {
		t.Fatal("the paused position changed as the tester clock advanced")
	}
	a.pl.Seek(time.Second)
	tt.Frame()
	after := n.lyricFrame.Peek()
	if after.current != before.current || after.position != time.Second || after.seek == before.seek || after.previous.text != "" {
		t.Fatal("the same-line seek did not snap the lyric drawing to its new position")
	}
}

// The invisible external notch opens on a top-edge dwell and passes
// clicks through both the hover target and the expanded rounded corner.
func TestNotchHiddenVirtualHover(t *testing.T) {
	a := newTestApp()
	a.settings.Notch = true
	a.settings.NotchVirtual = false
	n := &notch{a: a, w0: 200, h0: 24, winW: notchWindowW, winH: notchWindowH, screenX: 120, screenY: 80}
	center, top := int(n.screenX+n.winW/2), int(n.screenY)
	pt := mygo.Point{X: center, Y: top + 4}
	now := time.Unix(1, 0)
	n.pollAt(pt, now)
	if !n.lastInside.IsZero() || n.open || !n.passing {
		t.Fatal("the hidden notch took input below the top edge")
	}
	pt.Y = top
	n.pollAt(pt, now)
	if n.lastInside.IsZero() || n.open || !n.passing {
		t.Fatal("the top-edge hover target blocked clicks or opened before the dwell")
	}
	for elapsed := 50 * time.Millisecond; !n.open && elapsed <= time.Second; elapsed += 50 * time.Millisecond {
		n.pollAt(pt, now.Add(elapsed))
	}
	if !n.open {
		t.Fatal("resting at the top edge did not open the notch")
	}

	w, h := n.target()
	pt = mygo.Point{X: center + int(w/2) - 1, Y: top + int(h) - 1}
	n.pollAt(pt, n.lastInside)
	if !n.open || !n.passing {
		t.Fatal("the transparent corner intercepted clicks or closed the notch")
	}
	pt.X = center
	n.pollAt(pt, n.lastInside)
	if n.passing {
		t.Fatal("the visible panel passed clicks through")
	}
}

// Podcast episodes keep the normal controls and skip lyrics even if a
// source supplies timed text for an episode.
func TestNotchPodcastSkipsLyrics(t *testing.T) {
	a := newTestApp()
	a.settings.Notch, a.settings.NotchLyrics = true, true
	n := &notch{a: a, w0: 185, h0: 32, real: true, open: true, winW: notchWindowW, winH: notchWindowH}
	a.pl.Cue([]music.Track{{ID: "episode", Name: "Evening Radio", ShowID: "show", Duration: 24000}})
	const text = "These words belong to an episode"
	a.pl.SetLyrics([]lyrics.Line{{Text: text, At: time.Second, End: 8 * time.Second}})
	a.pl.Seek(4 * time.Second)
	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Frame()
	if _, visible := tt.AccessByRole(ui.RoleText, text); visible {
		t.Fatal("the podcast showed lyrics")
	}
	a.settings.NotchLyrics = false
	bump(a.settingsRev)
	_, withoutLyrics := n.target()
	a.settings.NotchLyrics = true
	bump(a.settingsRev)
	tt.Frame()
	if _, h := n.target(); h != withoutLyrics {
		t.Fatal("the podcast reserved space for lyrics")
	}
}
