// [INPUT]: The current lyric version, its playback position, and timing controls.
// [OUTPUT]: Live lyric timing previews and saved offsets for the current version.
// [POS]: Now Playing’s timing toolbar and lyric-line alignment action.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/player"
)

const lyricTimingStep = 100 * time.Millisecond

type lyricTimingSession struct {
	key          string
	value        *ui.Signal[float64]
	failed       *ui.Signal[bool]
	saved        time.Duration
	dragging     bool
	gesture      *lyricTimingGesture
	undo         time.Duration
	canUndo      *ui.Signal[bool]
	insideLyrics bool
	guideLine    *ui.Signal[int]
}

func (a *app) openLyricTiming(key string) {
	if key == "" || key != a.pl.LyricOffsetKey() {
		return
	}
	if current := a.lyricTiming.Peek(); current != nil && current.key == key {
		return
	}
	offset := a.pl.LyricOffset()
	if a.npPane.Peek() != paneStage {
		a.npPane.Set(paneLyrics)
	}
	if !a.nowPlaying.Peek() {
		a.npStill.Set(true)
		a.nowPlaying.Set(true)
	}
	a.lyricTiming.Set(&lyricTimingSession{
		key: key, value: ui.NewSignal(offset.Seconds()), failed: ui.NewSignal(false), saved: offset,
		canUndo: ui.NewSignal(false), guideLine: ui.NewSignal(-1),
	})
}

func (a *app) dismissLyricTiming() {
	if timing := a.lyricTiming.Peek(); timing != nil {
		if timing.gesture != nil {
			timing.gesture = nil
			if a.pl.LyricOffset() != timing.saved {
				a.updateLyricTiming(timing, timing.saved.Seconds(), false)
			}
		} else if timing.dragging {
			a.updateLyricTiming(timing, timing.value.Peek(), true)
		}
		if timing.failed.Peek() {
			a.toast.Set(T("Couldn't save lyric timing."))
		}
		a.lyricTiming.Set(nil)
	}
}

func lyricTimingDuration(seconds float64) time.Duration {
	return time.Duration(math.Round(seconds*1000)) * time.Millisecond
}

func (a *app) updateLyricTiming(timing *lyricTimingSession, seconds float64, commit bool) bool {
	if timing.key != a.pl.LyricOffsetKey() {
		return false
	}
	offset := max(-player.MaxLyricOffset, min(player.MaxLyricOffset, lyricTimingDuration(seconds)))
	timing.value.Set(offset.Seconds())
	if commit {
		if offset == timing.saved && offset == a.pl.LyricOffset() {
			return true
		}
		if err := a.pl.SetLyricOffset(timing.key, offset); err != nil {
			log.Printf("saving lyric timing: %v", err)
			timing.failed.Set(true)
			timing.value.Set(a.pl.LyricOffset().Seconds())
			return false
		}
		if offset != timing.saved {
			timing.undo = timing.saved
			timing.canUndo.Set(true)
		}
		timing.saved = offset
	} else if offset != a.pl.LyricOffset() {
		if err := a.pl.PreviewLyricOffset(timing.key, offset); err != nil {
			log.Printf("previewing lyric timing: %v", err)
			return false
		}
	}
	timing.failed.Set(false)
	return true
}

func lyricTimingLabel(seconds float64) string {
	amount := strconv.FormatFloat(math.Abs(seconds), 'f', 3, 64)
	amount = strings.TrimSuffix(strings.TrimRight(amount, "0"), ".")
	switch {
	case seconds < 0:
		return Tf("Earlier by %s s", amount)
	case seconds > 0:
		return Tf("Later by %s s", amount)
	default:
		return T("Original Timing")
	}
}

// alignLyricLine captures the position and original timestamp as the menu opens.
func (a *app) alignLyricLine(menu *ui.Menu, key string, index int) {
	lines, _ := a.pl.Lyrics()
	if key != a.pl.LyricOffsetKey() || index >= len(lines) {
		return
	}
	original := lines[index].At - a.pl.LyricOffset()
	position := a.pl.Position()
	menu.Item(T("Align This Line to Now")).OnClick(func() { a.alignLyricStart(key, original, position) })
}

func (a *app) alignLyricStart(key string, original, position time.Duration) {
	if key != a.pl.LyricOffsetKey() {
		return
	}
	offset := (position - original).Round(time.Millisecond)
	if offset < -player.MaxLyricOffset || offset > player.MaxLyricOffset {
		a.toast.Set(T("Lyric timing can only shift by up to 10 seconds."))
		return
	}
	if timing := a.lyricTiming.Peek(); timing != nil && timing.key == key {
		if !a.updateLyricTiming(timing, offset.Seconds(), true) {
			return
		}
	} else if offset != a.pl.LyricOffset() {
		if err := a.pl.SetLyricOffset(key, offset); err != nil {
			log.Printf("saving lyric timing: %v", err)
			a.toast.Set(T("Couldn't save lyric timing."))
			return
		}
	}
	if a.nowPlaying.Peek() {
		a.toast.Set(Tf("Line aligned · %s", lyricTimingLabel(offset.Seconds())))
	}
}

func (a *app) undoLyricTiming(timing *lyricTimingSession) {
	if timing.gesture == nil && !timing.dragging && timing.canUndo.Peek() &&
		a.updateLyricTiming(timing, timing.undo.Seconds(), true) {
		timing.canUndo.Set(false)
	}
}

func (a *app) lyricTimingShortcuts() {
	// The Undo button loses focus when its last edit is consumed.
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() { a.lyricTimingKey(ui.KeyEvent{Mods: ui.Cmd, Key: ui.KeyZ}) })
	for _, mods := range [...]ui.Modifiers{0, ui.Shift} {
		for _, key := range [...]ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
			ui.Shortcut(mods, key, func() { a.lyricTimingKey(ui.KeyEvent{Mods: mods, Key: key}) })
		}
	}
}

func (a *app) lyricTimingKey(k ui.KeyEvent) bool {
	timing := a.lyricTiming.Peek()
	if timing == nil {
		return false
	}
	if k.Mods == ui.Cmd && k.Key == ui.KeyZ {
		a.undoLyricTiming(timing)
		return true
	}
	if k.Mods != 0 && k.Mods != ui.Shift {
		return false
	}
	delta := lyricTimingStep
	if k.Mods == ui.Shift {
		delta = time.Second
	}
	switch k.Key {
	case ui.KeyLeft, ui.KeyDown:
		delta = -delta
	case ui.KeyRight, ui.KeyUp:
	default:
		return false
	}
	if timing.gesture == nil && !timing.dragging {
		a.updateLyricTiming(timing, timing.value.Peek()+delta.Seconds(), true)
	}
	return true
}

func (a *app) lyricTimingToolbar(row ui.Element, timing *lyricTimingSession, accent func() style.Color, stage bool) {
	step := func(delta time.Duration) {
		a.updateLyricTiming(timing, timing.value.Peek()+delta.Seconds(), true)
	}
	valueWidth := float32(144)
	if i18n.Language() == i18n.Chinese {
		valueWidth = 90
	}
	row.Style(style.Gap(10)).OnPressOutside(func() {
		if stage || !timing.insideLyrics {
			a.dismissLyricTiming()
		}
	}).Children(func() {
		if stage {
			ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Icon(iconLyrics).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.72)))
				ui.Text(T("Lyric Timing")).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.TextColor(white.Alpha(0.85)))
			})
		}
		ui.Text(func() string { return lyricTimingLabel(timing.value.Get()) }).Style(
			style.Width(valueWidth), style.FontSize(14), style.FontWeight(600), style.FontFeatures("tnum"),
			style.SingleLine(true), style.TextColor(white),
		)
		if stage {
			ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
				iconButton(iconBack, 16, white.Alpha(0.78), T("Earlier")).Style(style.Height(npTabsHeight)).
					Tooltip(lyricTimingLabel(-lyricTimingStep.Seconds())).OnClick(func() { step(-lyricTimingStep) })
				a.lyricTimingSlider(timing, accent, a.lyricTimingKey)
				iconButton(iconForward, 16, white.Alpha(0.78), T("Later")).Style(style.Height(npTabsHeight)).
					Tooltip(lyricTimingLabel(lyricTimingStep.Seconds())).OnClick(func() { step(lyricTimingStep) })
			})
		}
		ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
			iconButton(iconUndo, 15, white.Alpha(0.78), T("Undo")).Key("timing-undo").Style(style.Height(npTabsHeight)).
				Disabled(func() bool { return !timing.canUndo.Get() }).OnClick(func() { a.undoLyricTiming(timing) })
			reset, done := T("Reset"), T("Done")
			pillButton(nil, reset, style.Transparent, white.Alpha(0.78)).
				Style(style.Height(npTabsHeight), style.Padding(0, 10)).Label(reset).
				OnClick(func() { a.updateLyricTiming(timing, 0, true) })
			pillButton(nil, done, white.Alpha(0.14), white).
				Style(style.Height(npTabsHeight), style.Padding(0, 12)).Label(done).OnClick(a.dismissLyricTiming)
		})
		ui.Show(timing.failed, func() {
			ui.Text(T("Couldn't save lyric timing.")).Style(
				style.Position(style.Absolute), style.Left(0), style.Top(npTabsHeight+2),
				style.FontSize(12), style.SingleLine(true), style.TextColor(style.Hex("#ffae9f")),
			)
		})
	})
}

func (a *app) lyricTimingSlider(timing *lyricTimingSession, accent func() style.Color, arrow func(ui.KeyEvent) bool) {
	const inset = 7
	limit, step := player.MaxLyricOffset.Seconds(), lyricTimingStep.Seconds()
	slider := ui.SliderBase(timing.value, -limit, limit, ui.SliderOptions{Step: step}).Key("timing-slider").Style(
		style.Width(230), style.Height(npTabsHeight), style.Padding(0, inset), style.Cursor(style.CursorPointer),
	).Label(T("Lyric Timing")).Tooltip(T("Use arrow keys for 0.1 s or hold Shift for 1 s.")).AutoFocus()
	// Preserve milliseconds from line alignment when applying a keyboard step.
	slider.OnKey(arrow)
	dragValue := func() float64 {
		seconds := timing.value.Peek()
		// Make zero easy to hit with the pointer on the short rail.
		if math.Abs(seconds) < 2.5*step {
			return 0
		}
		return seconds
	}
	slider.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				timing.dragging = true
			}
		case ui.PointerRelease, ui.PointerCancel:
			if timing.dragging {
				timing.dragging = false
				a.updateLyricTiming(timing, dragValue(), true)
			}
		}
	})
	slider.OnChange(func() {
		if timing.dragging {
			a.updateLyricTiming(timing, dragValue(), false)
			return
		}
		a.updateLyricTiming(timing, timing.value.Peek(), true)
	})
	ui.Effect(func() {
		timing.value.Get()
		accent()
		slider.Repaint()
	})
	slider.Draw(func(p *ui.Painter, r ui.Rect) {
		x, w := r.X+inset, r.W-2*inset
		mid, y := x+w/2, r.Y+r.H/2
		knob := mid + float32(timing.value.Peek()/limit)*w/2
		p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, white.Alpha(0.24), 1.5)
		if knob != mid {
			fill := p.Theme().Resolve(accent()).Mix(white, 0.45)
			p.Fill(ui.Rect{X: min(mid, knob), Y: y - 1.5, W: abs32(knob - mid), H: 3}, fill, 1.5)
		}
		p.Fill(ui.Rect{X: mid - 1, Y: y - 7, W: 2, H: 14}, white.Alpha(0.62), 1)
		p.Fill(ui.Rect{X: knob - 5, Y: y - 5, W: 10, H: 10}, white.Alpha(0.94), 5)
	})
}
