// [INPUT]: The notch's spring progress, panel geometry, and current track.
// [OUTPUT]: Camera-safe shared cover geometry, the cover button, and compact levels.
// [POS]: The notch player's shared motion and cover presentation.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// notchMotion describes the layout in DIPs from the panel's horizontal center.
// Its children use a bounded progress while the panel itself can overshoot.
type notchMotion struct {
	progress, greeting              float32
	width, height, housing          float32
	compactWidth                    float32
	activity, lyrics, compactLyrics bool
	inline, compactRest             bool
}

func notchProgress(p float32) float32 { return min(1, max(0, p)) }

func notchMix(from, to, p float32) float32 { return from + (to-from)*p }

func notchCompactWidth(base, housing float32, activity bool) float32 {
	if activity {
		return base + 2*max(0, housing-12) + 20
	}
	return base
}

func (m notchMotion) expandedOpacity() float32 { return notchProgress(m.progress*1.4 - 0.4) }

func (m notchMotion) expandedShift() float32 { return (m.progress - 1) * 10 }

func (m notchMotion) expandedOnlyOpacity(r ui.Rect) float32 {
	// Wait until the new content fits, including on a screen whose panel
	// starts at zero width. It has no source position on that screen.
	room := min(m.width/2-max(-r.X, r.X+r.W), m.height-r.Y-r.H)
	return min(m.expandedOpacity(), notchProgress(room/notchOpenInset))
}

func (m notchMotion) compactCover(width float32) ui.Rect {
	size := max(0, m.housing-12)
	return ui.Rect{X: -width/2 + notchWingInset, Y: (m.housing - size) / 2, W: size, H: size}
}

func (m notchMotion) expandedCover() ui.Rect {
	return ui.Rect{X: -notchOpenW/2 + notchOpenInset, Y: m.housing + notchOpenTop + notchOpenPadding, W: notchCoverSize, H: notchCoverSize}
}

func notchCoverBounds(compact, expanded ui.Rect, housing, progress float32) ui.Rect {
	size := notchMix(compact.W, expanded.W, progress)
	x := notchMix(compact.X, expanded.X, progress)
	y := notchMix(compact.Y, expanded.Y, progress)
	if compactRight, expandedRight := compact.X+compact.W, expanded.X+expanded.W; expandedRight > compactRight {
		// On a wider housing, grow along its left edge until the cover's
		// top clears the camera. Then finish the inward part of the move.
		below := notchProgress((y - housing) / (expanded.Y - housing))
		x = notchMix(compactRight, expandedRight, below) - size
	}
	return ui.Rect{X: x, Y: y, W: size, H: size}
}

type notchCoverFrame struct {
	bounds          ui.Rect
	radius, opacity float32
}

const notchCoverHoverScale = 1.05

func (m notchMotion) cover(lyrics notchLyricLayout) notchCoverFrame {
	expanded := m.expandedCover()
	compact := m.compactCover(m.compactWidth)
	switch {
	case m.greeting > 0.02 && m.progress == 0:
		compact = m.compactCover(m.width)
		if compact.W > 0 {
			return notchCoverFrame{compact, compact.W * 0.28, m.greeting}
		}
		return notchCoverFrame{}
	case m.activity && compact.W > 0:
		bounds := notchCoverBounds(compact, expanded, m.housing, m.progress)
		return notchCoverFrame{bounds, notchMix(compact.W*0.28, notchCoverRadius, m.progress), 1}
	default:
		expanded.Y += m.expandedShift()
		opacity := m.expandedOnlyOpacity(expanded)
		if lyrics.shared {
			// A closing cover can still be lifting under the pointer. Leave
			// room for its painted edge until the hover animation settles.
			lift := expanded.H * (notchCoverHoverScale - 1) / 2
			gap := lyrics.bounds.Y - expanded.Y - expanded.H - lift
			opacity = min(opacity, notchProgress(gap/(notchOpenGap-lift)))
		}
		return notchCoverFrame{expanded, notchCoverRadius, opacity}
	}
}

func (n *notch) sharedCover(tr *music.Track, frame *ui.Memo[notchCoverFrame], motion *ui.Memo[notchMotion]) {
	a := n.a
	hovered := ui.NewSignal(false)
	lift := ui.AnimateTo(func() float32 {
		if hovered.Get() && motion.Get().progress >= 1 {
			return notchCoverHoverScale
		}
		return 1
	}, ui.Snappy)
	cov := ui.ButtonBase().Key("cover").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0),
		style.Width(notchCoverSize), style.Height(notchCoverSize), style.Overflow(style.Clip),
		style.Radius(func() float32 {
			f := frame.Get()
			return f.radius * notchCoverSize / f.bounds.W
		}),
		ui.LiveOpacity(func() float32 { return frame.Get().opacity }),
		ui.LivePose(func() style.Transform {
			b := frame.Get().bounds
			return style.Transform{
				X:     b.X + motion.Get().width/2 + (b.W-notchCoverSize)/2,
				Y:     b.Y + (b.H-notchCoverSize)/2,
				Scale: b.W / notchCoverSize * lift.Get(),
			}
		}),
	).FocusRing(false).DimDisabled(false).Label(T("Open Now Playing"))
	cov.Disabled(func() bool { return motion.Get().expandedOpacity() <= 0 }).OnHover(hovered.Set)
	cov.Children(func() {
		a.cover(tr.Album.ImageURL, notchCoverPixels, notchCoverSize, 0)
	})
	cov.OnClick(func() {
		a.nowPlaying.Set(true)
		a.showMain()
	})
}

func (n *notch) compactLevels(tr *music.Track, openAnim *ui.Animated, h float32) {
	ui.Row().Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(h), style.Padding(0, notchWingInset, 0, notchWingInset),
		style.Align(style.Center), style.Justify(style.End),
		ui.LiveOpacity(func() float32 { return 1 - openAnim.Get() }),
	).Children(func() {
		n.levels(tr, 16, max(0, h-12)*0.7, 4)
	})
}
