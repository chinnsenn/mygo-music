// [INPUT]: Committed lyric row geometry and the playback position at pointer press.
// [OUTPUT]: A live offset preview, followed by one saved edit on release.
// [POS]: Direct timing gestures in the split Lyrics pane.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/player"
)

const (
	lyricGuideFraction = 0.3
	lyricDragThreshold = 4
	lyricSnapDistance  = 5
)

type lyricTimingPoint struct {
	y  float32
	at time.Duration
}

type lyricTimingGesture struct {
	points   []lyricTimingPoint
	position time.Duration
	bias     time.Duration
	origin   float32
	press    ui.Point
	guide    float32
	margin   float32
	line     int
	wordLine int
	rowCount int
	original time.Duration
	dragged  bool
}

// The pinned MyGo version exposes retained element bounds. The row registry
// lives with its scroll view and drops each row when that row is removed.
func lyricTimingRow(scroll ui.Rect, el ui.Element, scrollY float32) (float32, bool) {
	if !el.Valid() {
		return 0, false
	}
	r := el.LayoutBounds()
	return r.Y + r.H/2 - scroll.Y + scrollY, r.H > 0
}

func lyricTimingY(first, last lyricTimingPoint, at time.Duration) float32 {
	span := last.at - first.at
	if span <= 0 {
		return first.y
	}
	return first.y + (last.y-first.y)*float32(float64(at-first.at)/float64(span))
}

func lyricTimingSegment(next, n int) int { return min(max(1, next), n-1) }

func lyricGuideY(height float32) float32 { return height * lyricGuideFraction }

func lyricTimingAt(y float32, first, last lyricTimingPoint) time.Duration {
	at := first.at
	if gap := last.y - first.y; gap > 0 {
		at += time.Duration(math.Round(float64(last.at-first.at) * float64((y-first.y)/gap)))
	}
	return at
}

func (a *app) lyricTimingFollowY(scroll ui.Element, rows map[int]ui.Element, lines []lyrics.Line) (float32, bool) {
	if len(lines) == 0 {
		return 0, true
	}
	box, y, at := scroll.LayoutBounds(), a.lyricScroll.Y(), a.pl.Position()
	next := sort.Search(len(lines), func(i int) bool { return lines[i].At >= at })
	first := max(0, min(next-1, len(lines)-1))
	y1, ok := lyricTimingRow(box, rows[first], y)
	if !ok {
		return 0, false
	}
	if next > 0 && next < len(lines) {
		y2, ok := lyricTimingRow(box, rows[next], y)
		if !ok {
			return 0, false
		}
		y1 = lyricTimingY(lyricTimingPoint{y1, lines[first].At}, lyricTimingPoint{y2, lines[next].At}, at)
	}
	return max(0, y1-lyricGuideY(box.H)), true
}

func (a *app) lyricTimingPointer(scroll ui.Element, rows map[int]ui.Element, linesFn func() []lyrics.Line, curFn func() int, key string, quietFn func() bool, follow *ui.Signal[int], wheel *ui.Signal[bool], accent func() style.Color) func(ui.PointerEvent, int) {
	c := ui.Current()
	var cancelWheel func()
	ui.OnCleanup(func() {
		if cancelWheel != nil {
			cancelWheel()
		}
	})
	ui.Watch(func() bool {
		timing := a.lyricTiming.Get()
		return timing != nil && timing.key == key && a.nowPlaying.Get() && a.ps.playing.Get() &&
			!wheel.Get() && (quietFn == nil || !quietFn())
	}, func(playing, _ bool) {
		if !playing {
			return
		}
		var lastFrame time.Time
		loop := ui.OnFrame(func(f ui.Frame) bool {
			timing := a.lyricTiming.Peek()
			if timing == nil || timing.key != key || !a.nowPlaying.Peek() {
				return false
			}
			if timing.gesture == nil && f.Now.Sub(lastFrame) >= time.Second/30 {
				lastFrame = f.Now
				if y, ok := a.lyricTimingFollowY(scroll, rows, ui.Untrack(linesFn)); ok && abs32(y-a.lyricScroll.Y()) >= 0.5 {
					a.lyricScroll.ScrollTo(0, y)
				}
			}
			return true
		})
		ui.OnCleanup(loop.Stop)
	})
	handle := func(ev ui.PointerEvent, line int) {
		timing := a.lyricTiming.Peek()
		if timing == nil || timing.key != key || key != a.pl.LyricOffsetKey() || ev.Button != 0 {
			return
		}
		if ev.Kind == ui.PointerPress {
			lines, _ := a.pl.Lyrics()
			if len(lines) == 0 {
				return
			}
			box, scrollY := scroll.LayoutBounds(), a.lyricScroll.Y()
			position, offset := a.pl.Position(), a.pl.LyricOffset()
			g := &lyricTimingGesture{
				press: ev.Window, position: position, guide: lyricGuideY(box.H), margin: min(32, box.H*0.08),
				line: line, wordLine: curFn(), rowCount: len(lines),
			}
			if line >= 0 && line < len(lines) {
				g.original = lines[line].At - offset
			}
			g.points = make([]lyricTimingPoint, 0, max(2, len(lines)))
			for i, l := range lines {
				y, ok := lyricTimingRow(box, rows[i], scrollY)
				if !ok {
					g.points = nil
					break
				}
				g.points = append(g.points, lyricTimingPoint{y, l.At - offset})
			}
			if len(g.points) == 1 {
				first := g.points[0]
				span := max(time.Second, lines[0].End-lines[0].At)
				g.points = append(g.points, lyricTimingPoint{first.y + rows[0].LayoutBounds().H, first.at + span})
			}
			if len(g.points) >= 2 {
				originalTime := position - offset
				at := max(g.points[0].at, min(originalTime, g.points[len(g.points)-1].at))
				j := lyricTimingSegment(sort.Search(len(g.points), func(i int) bool { return g.points[i].at >= at }), len(g.points))
				g.origin = lyricTimingY(g.points[j-1], g.points[j], at)
				// Wheel browsing leaves another part of the timeline under the
				// guide. Start there and measure the edit relative to that view.
				visible := scrollY + g.guide
				if wheel.Peek() || abs32(g.origin-visible) > 1 {
					g.origin = visible
					j = lyricTimingSegment(sort.Search(len(g.points), func(i int) bool { return g.points[i].y >= visible }), len(g.points))
					at = lyricTimingAt(visible, g.points[j-1], g.points[j])
				}
				g.bias = originalTime - at
			}
			a.lyricScroll.ScrollTo(0, scrollY)
			timing.gesture = g
			return
		}
		g := timing.gesture
		if g == nil {
			return
		}
		dx, dy := ev.Window.X-g.press.X, ev.Window.Y-g.press.Y
		if ev.Kind == ui.PointerMove || ev.Kind == ui.PointerRelease {
			if !g.dragged && max(abs32(dx), abs32(dy)) >= lyricDragThreshold {
				g.dragged = true
			}
			if g.dragged && len(g.points) >= 2 {
				a.previewLyricGesture(timing, g, dy)
			}
		}
		switch ev.Kind {
		case ui.PointerRelease, ui.PointerCancel:
			timing.gesture = nil
			timing.guideLine.Set(-1)
			if ev.Kind == ui.PointerCancel {
				a.updateLyricTiming(timing, timing.saved.Seconds(), false)
			} else if g.dragged {
				a.updateLyricTiming(timing, timing.value.Peek(), true)
			} else if g.line >= 0 && scroll.Bounds().Contains(ev.Window) && rows[g.line].Bounds().Contains(ev.Window) {
				a.alignLyricStart(key, g.original, g.position)
			}
			if cancelWheel != nil {
				cancelWheel()
				cancelWheel = nil
			}
			wheel.Set(false)
			bump(follow)
		}
	}
	scroll.ObserveInput(func(ev ui.InputEvent) {
		if timing := a.lyricTiming.Peek(); timing != nil && ev.Kind == ui.InputPointerDown {
			timing.insideLyrics = true
		}
	}).OnPointer(func(ev ui.PointerEvent) { handle(ev, -1) }).OnScroll(func(ui.ScrollEvent) bool {
		timing := a.lyricTiming.Peek()
		if timing == nil {
			return false
		}
		if timing.gesture != nil {
			return true
		}
		wheel.Set(true)
		if cancelWheel != nil {
			cancelWheel()
		}
		cancelWheel = c.After(1200*time.Millisecond, func() {
			cancelWheel = nil
			wheel.Set(false)
		})
		return false
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		if timing := a.lyricTiming.Peek(); timing != nil && timing.key == key {
			y := r.Y + lyricGuideY(r.H)
			ink := p.Theme().Resolve(accent()).Mix(white, 0.65)
			strength := float32(0.22)
			if timing.guideLine.Peek() >= 0 {
				strength = 0.36
			}
			p.FillGradient(ui.Rect{X: r.X + 7, Y: y - 0.5, W: max(0, r.W-29), H: 1},
				ui.LinearGradient{Angle: 90, From: ink.Alpha(strength), To: ink.Alpha(0.03)}, 0)
			p.Fill(ui.Rect{X: r.X + 1, Y: y - 3, W: 6, H: 6}, ink.Alpha(0.94), 3)
		}
	})
	ui.Effect(func() {
		if timing := a.lyricTiming.Get(); timing != nil && timing.key == key {
			timing.guideLine.Get()
			accent()
		}
		scroll.Repaint()
	})
	return handle
}

func (a *app) previewLyricGesture(timing *lyricTimingSession, g *lyricTimingGesture, dy float32) {
	y := g.origin - dy
	points := g.points
	next := sort.Search(len(points), func(i int) bool { return points[i].y >= y })
	j := lyricTimingSegment(next, len(points))
	first, last := points[j-1], points[j]
	nearest := j - 1
	if abs32(last.y-y) < abs32(first.y-y) {
		nearest = j
	}
	point := points[nearest]
	if abs32(point.y-y) <= lyricSnapDistance && abs32(point.y-g.origin) > lyricSnapDistance {
		y = point.y
	}
	offset := g.position - g.bias - lyricTimingAt(y, first, last)
	limit := player.MaxLyricOffset
	if offset < -limit || offset > limit {
		offset = max(-limit, min(limit, offset))
		at := g.position - g.bias - offset
		j = lyricTimingSegment(sort.Search(len(points), func(i int) bool { return points[i].at >= at }), len(points))
		y = lyricTimingY(points[j-1], points[j], at)
		nearest = j - 1
		if abs32(points[j].y-y) < abs32(points[j-1].y-y) {
			nearest = j
		}
	}
	// Allow a drag to start in the padding if the listener browsed there,
	// while keeping it from moving the words even farther out of view.
	minY := min(g.origin, points[0].y-g.margin)
	maxY := max(g.origin, points[g.rowCount-1].y+g.margin)
	y = max(minY, min(maxY, y))
	a.lyricScroll.ScrollTo(0, max(0, y-g.guide))
	timing.guideLine.Set(min(nearest, g.rowCount-1))
	a.updateLyricTiming(timing, offset.Seconds(), false)
}
