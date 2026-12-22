// [INPUT]: The notch's spring progress, panel geometry, and current track.
// [OUTPUT]: Camera-safe shared cover and spectrum geometry, with live levels in the cover's tint.
// [POS]: The notch player's shared motion, cover and spectrum presentation.
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md

package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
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

const (
	notchHeaderGap      = 14
	notchCompactLevelsW = 16
	notchLevelsW        = 26
	notchLevelsH        = 22
	notchLikeIconSize   = 17
	notchLikeSize       = notchLikeIconSize + 16
)

type notchLevelsFrame struct {
	bounds         ui.Rect
	opacity, morph float32
}

func (m notchMotion) compactLevels(width float32) ui.Rect {
	h := max(0, m.housing-12) * 0.7
	return ui.Rect{X: width/2 - notchWingInset - notchCompactLevelsW, Y: (m.housing - h) / 2, W: notchCompactLevelsW, H: h}
}

func (m notchMotion) expandedLevels() ui.Rect {
	return ui.Rect{X: notchOpenW/2 - notchOpenInset - notchLevelsW, Y: m.expandedCover().Y + (notchCoverSize-notchLevelsH)/2, W: notchLevelsW, H: notchLevelsH}
}

func (m notchMotion) levels(lyrics notchLyricLayout) notchLevelsFrame {
	expanded := m.expandedLevels()
	compact := m.compactLevels(m.compactWidth)
	if !m.activity || compact.H <= 0 {
		if m.greeting > 0.02 && m.progress == 0 && compact.H > 0 {
			return notchLevelsFrame{m.compactLevels(m.width), m.greeting, 0}
		}
		opacity := m.expandedOnlyOpacity(expanded)
		if lyrics.shared {
			gap := lyrics.bounds.Y - expanded.Y - expanded.H
			opacity = min(opacity, notchProgress(gap/notchOpenGap))
		}
		return notchLevelsFrame{expanded, opacity, 1}
	}

	p := m.progress
	w := notchMix(compact.W, expanded.W, p)
	h := notchMix(compact.H, expanded.H, p)
	y := notchMix(compact.Y, expanded.Y, p)
	x := notchMix(compact.X, expanded.X, p)
	if compact.X > expanded.X {
		// The meter moves inward on a wide housing once its top clears the camera.
		below := notchProgress((y - m.housing) / (expanded.Y - m.housing))
		x = notchMix(compact.X, expanded.X, below)
	}
	return notchLevelsFrame{ui.Rect{X: x, Y: y, W: w, H: h}, 1, p}
}

func (m notchMotion) likeOpacity(levels notchLevelsFrame) float32 {
	slot := m.expandedLevels()
	right := slot.X - notchHeaderGap
	top := slot.Y + (notchLevelsH-notchLikeSize)/2.0 + m.expandedShift()
	room := min(m.width/2-right, m.height-top-notchLikeSize)
	if levels.opacity > 0 {
		// Reveal the button once the moving spectrum has passed its right edge.
		room = min(room, levels.bounds.X-right)
	}
	return notchProgress(room / notchHeaderGap)
}

func (n *notch) sharedLevels(tr *music.Track, frame *ui.Memo[notchLevelsFrame], motion *ui.Memo[notchMotion]) {
	a := n.a
	box := ui.Box().Key("notch-levels").IgnoreInput(true).Style(
		style.Position(style.Absolute),
		style.Left(func() style.Length { return style.Length(frame.Get().bounds.X + motion.Get().width/2) }),
		style.Top(func() style.Length { return style.Length(frame.Get().bounds.Y) }),
		style.Width(func() style.Length { return style.Length(frame.Get().bounds.W) }),
		style.Height(func() style.Length { return style.Length(frame.Get().bounds.H) }),
		ui.LiveOpacity(func() float32 { return frame.Get().opacity }),
	)
	key := sized(tr.Album.ImageURL, notchCoverPixels)
	ui.Effect(func() {
		a.art.watch(key, false)
		a.ps.playing.Get()
		frame.Get()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		f := frame.Peek()
		if r.Empty() || f.opacity <= 0 {
			return
		}
		color := white
		if art := a.art.get(key, false); art != nil && !art.failed {
			color = art.tint.Mix(white, 0.35)
		}
		lv, live := a.pl.Levels()
		n.bars.step(p.Now(), lv, live)
		drawNotchBars(p, r, &n.bars, f.morph, color)
		if live || n.bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrameRate(24)
		}
	})
}

func drawNotchBars(p *ui.Painter, r ui.Rect, st *barState, morph float32, color style.Color) {
	const minH = 2.5
	switch morph {
	case 0:
		drawBars(p, r, st, 4, color, minH)
	case 1:
		drawBars(p, r, st, 5, color, minH)
	default:
		w, gap := barSpacing(r.W, 4+morph)
		for i := range 4 {
			h := notchMix(st.barHeight(i, 4, r.H, minH), st.barHeight(i, 5, r.H, minH), morph)
			x := r.X + float32(i)*(w+gap)
			p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
		}
		// Grow the fifth bar and the gap before it from the right edge.
		h := st.barHeight(4, 5, r.H, minH) * morph
		x := r.X + r.W - w*morph
		w *= morph
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}
