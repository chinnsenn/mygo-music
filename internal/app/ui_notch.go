package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// notch is the quick player around the camera housing at the top of the
// screen: black like the housing, it grows out of it as music plays (the
// cover on the left, the music's levels on the right) and opens into the
// player under the pointer. On a display without a notch it hangs from the
// top of the screen all the same.
type notch struct {
	a   *app
	win *mygo.Window

	w0, h0      float32 // the housing's size, or the virtual notch's base size
	real        bool    // the display has a physical obstruction
	belowMenu   bool    // use safe placement when a built-in screen's geometry is incomplete
	winW, winH  float32
	screenX     float32 // the window's left on the screen
	screenY     float32
	geometry    notchDisplayGeometry
	lastHousing notchDisplayGeometry

	open       bool // the pointer is over it: it shows the player
	hello      bool // it shows itself, turned off, with a way to keep it
	rev        *ui.Signal[int]
	enteredAt  time.Time
	lastInside time.Time
	passing    bool   // clicks pass through to what is under the window
	watched    bool   // the pointer's moves poll
	unwatch    func() // stops them polling, nil while they don't
	active     bool   // the app is active, when they go unseen over the menu bar
	polling    bool   // a poll is due

	width, height, openness *ui.Animated
	lyricFrame              *ui.Signal[notchLyricFrame]
	bars                    barState
	scrub                   scrubState
}

func (n *notch) init() {
	if n.rev == nil {
		n.rev = ui.NewSignal(0)
	}
}

func (n *notch) bump() {
	n.init()
	bump(n.rev)
}

const (
	notchOpenW       = 468
	notchIdleW       = 330
	notchHelloW      = 340
	notchWindowW     = notchOpenW + 60
	notchWindowH     = 352 // room for the lyric block, spring overshoot and shadow
	notchOpenInset   = 22
	notchOpenTop     = 6
	notchOpenPadding = 8
	notchOpenGap     = 12
	notchCoverSize   = 60
	notchCoverRadius = 12
	notchCoverPixels = 240
	notchWingInset   = 7
)

func newNotch(a *app) *notch {
	n := &notch{a: a, rev: ui.NewSignal(0), winW: notchWindowW, winH: notchWindowH}
	n.measure()
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         Tf("%s Mini Player", mygo.App.Name()),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		X:             int(n.screenX),
		Y:             int(n.screenY),
		Width:         int(n.winW),
		Height:        int(n.winH),
		Content:       ui.View(n.view),
	})
	// Escape and the like close a panel: this one stays, until the app quits.
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	raiseAboveMenuBar(n.win.NativeHandle())
	n.win.SetIgnoreMouseEvents(true)
	n.passing = true
	if a.settings.Notch {
		n.pin()
		n.win.ShowInactive()
	}
	mygo.Screen.OnDisplaysChanged(n.refreshDisplay)
	// The pointer's moves wake the notch: it polls only while one may
	// soon open or close it, and costs nothing at rest.
	n.active = true
	mygo.App.OnDidBecomeActive(func() {
		n.active = true
		n.refreshDisplay()
	})
	mygo.App.OnDidResignActive(func() { n.active = false })
	n.watch()
	n.poll()
	return n
}

// watch follows the pointer's moves while the notch shows, turned on or
// greeting. Otherwise it lets them be: each, anywhere on the screen, would
// wake the app for nothing.
func (n *notch) watch() {
	on := n.a.settings.Notch || n.hello
	switch {
	case on && n.unwatch == nil:
		n.unwatch, n.watched = watchPointer(n.poll)
	case !on && n.unwatch != nil:
		n.unwatch()
		n.unwatch, n.watched = nil, false
	}
}

type notchDisplayGeometry struct {
	id                         int64
	centerX, topY              float64 // AppKit screen coordinates, in points
	screenY                    float32 // top in MyGo's top-left screen coordinates
	housingW, housingH, menuH  float64
	positioned, builtin, clear bool
}

func notchDisplaySize(g notchDisplayGeometry) (w, h float32, real, belowMenu bool) {
	if g.housingH > 0 {
		if g.housingW <= 0 {
			// Leave room for the cover and levels when the wing bounds are missing.
			g.housingW = notchIdleW
		}
		return float32(g.housingW), float32(g.housingH), true, false
	}
	if g.menuH <= 0 {
		g.menuH = 32
	}
	return 200, float32(g.menuH), false, g.builtin && !g.clear
}

// measure hydrates the layout and the window's anchors together.
func (n *notch) measure() {
	g := notchScreen()
	if !g.positioned {
		d := mygo.Screen.PrimaryDisplay()
		g.id = d.ID
		g.centerX = float64(d.Bounds.X) + float64(d.Bounds.Width)/2
		g.screenY = float32(d.Bounds.Y)
		g.menuH = float64(d.WorkArea.Y - d.Bounds.Y)
		g.builtin = runtime.GOOS == "darwin"
	} else if g.housingH == 0 && !g.clear {
		// A disagreeing snapshot is also unsafe for inline text.
		d := mygo.Screen.PrimaryDisplay()
		g.builtin = d.Internal || d.ID != g.id
	}
	n.applyDisplayGeometry(g)
}

func (n *notch) applyDisplayGeometry(g notchDisplayGeometry) {
	if g.housingH > 0 {
		n.lastHousing = g
	} else if g.id == n.lastHousing.id && n.lastHousing.housingH > 0 {
		// During screen reconfiguration AppKit can briefly report no obstruction.
		g.housingW, g.housingH = n.lastHousing.housingW, max(g.menuH, n.lastHousing.housingH)
	}
	x, y := float32(g.centerX)-n.winW/2, g.screenY
	if n.geometry.id != g.id || n.screenX != x || n.screenY != y {
		n.enteredAt, n.lastInside = time.Time{}, time.Time{}
	}
	n.screenX, n.screenY, n.geometry = x, y, g
	w, h, real, belowMenu := notchDisplaySize(g)
	if n.belowMenu != belowMenu {
		n.belowMenu = belowMenu
		n.bump()
	}
	n.setGeometry(w, h, real)
}

func (n *notch) setGeometry(w, h float32, real bool) {
	if n.w0 != w || n.h0 != h || n.real != real {
		n.w0, n.h0, n.real = w, h, real
		n.bump()
	}
}

func (n *notch) housingHeight() float32 {
	n.rev.Get()
	return n.h0
}

func (n *notch) refreshDisplay() {
	n.measure()
	if n.win.IsVisible() {
		n.pin()
	}
	n.poll()
}

func (n *notch) pin() {
	if g := n.geometry; g.positioned {
		pinToTop(n.win.NativeHandle(), g.centerX, g.topY, float64(n.winW), float64(n.winH))
	}
}

func (n *notch) show() {
	n.measure()
	n.pin()
	n.win.ShowInactive()
}

// setEnabled shows the notch player, or hides it for good, as the
// settings say.
func (n *notch) setEnabled(on bool) {
	if n.win == nil {
		n.bump()
		return // as in tests
	}
	if on == n.win.IsVisible() {
		n.bump()
		n.watch()
		return
	}
	if on {
		n.show()
		n.bump()
		n.watch()
		n.poll()
		return
	}
	n.open, n.hello = false, false
	n.bump()
	n.win.Hide()
	n.watch()
}

// greet shows the notch once, as the first song plays, to a listener who
// never turned it on: it grows out of the housing, or the top of a screen
// without one, with the song and a way to keep it, and goes back in.
func (n *notch) greet() {
	s := &n.a.settings
	if runtime.GOOS != "darwin" || s.Notch || s.NotchGreeted {
		return
	}
	s.NotchGreeted = true
	s.save()
	bump(n.a.settingsRev)
	n.hello = true
	n.bump()
	if n.win == nil {
		return // as in tests
	}
	n.show()
	n.watch()
	n.poll()
	n.byeSoon(7 * time.Second)
}

// byeSoon ends the greeting after d, unless the pointer is on it then.
func (n *notch) byeSoon(d time.Duration) {
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			switch {
			case !n.hello:
			case n.open || !n.passing:
				n.byeSoon(2 * time.Second)
			default:
				n.bye()
			}
		})
	})
}

// bye ends the greeting: the notch goes back into the housing and, still
// turned off, hides there.
func (n *notch) bye() {
	n.hello = false
	n.bump()
	if n.a.settings.Notch {
		return
	}
	n.open = false
	n.passing = true
	if n.win != nil {
		n.win.SetIgnoreMouseEvents(true)
	}
	n.bump()
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if !n.hello && !n.a.settings.Notch {
				if n.win != nil {
					n.win.Hide()
				}
				n.watch()
			}
		})
	})
}

// keep turns the notch player on, from its greeting.
func (n *notch) keep() {
	n.hello = false
	n.a.settings.Notch = true
	n.a.settings.save()
	bump(n.a.settingsRev)
	n.setEnabled(true)
}

// target returns the size the shape goes to.
func (n *notch) target() (w, h float32) {
	tr := n.a.pl.Current()
	s := &n.a.settings
	var lyrics notchLyricFrame
	lyricsEnabled := tr != nil && s.Notch && s.NotchLyrics
	if lyricsEnabled && n.lyricFrame != nil {
		lyrics = n.lyricFrame.Peek()
	}
	lyric := lyrics.current.text != ""
	switch {
	case n.open && tr == nil:
		return notchIdleW, n.h0 + 72
	case n.open:
		h = n.h0 + 178
		if lyric {
			h += notchExpandedLyricH
		}
		return notchOpenW, h
	case n.hello && tr != nil:
		return notchHelloW, n.h0 + 58
	case !n.real && !s.NotchVirtual:
		// Leave the menu bar clear until the pointer asks for the player.
		return 0, 0
	}
	w, h = notchCompactWidth(n.w0, n.h0, tr != nil && s.NotchActivity && s.Notch), n.h0
	if lyric && (n.real || n.belowMenu) {
		h += notchCompactLyricH
	}
	h += lyrics.previewHeight()
	return w, h
}

// cursorPoint is where the pointer is on the screen.
var cursorPoint = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// poll follows the pointer, which the window cannot always see: it lets
// clicks through where it draws nothing, and opens while over it.
func (n *notch) poll() {
	if !n.a.settings.Notch && !n.hello {
		return
	}
	n.pollAt(cursorPoint(), time.Now())
}

func (n *notch) pollAt(pt mygo.Point, now time.Time) {
	w, h := n.target()
	x := n.screenX + (n.winW-w)/2
	px, py := float32(pt.X), float32(pt.Y)
	slack := float32(6)
	inside := px >= x-slack && px <= x+w+slack && py >= n.screenY-slack && py <= n.screenY+h+slack
	if !n.real && !n.a.settings.NotchVirtual && !n.open && !n.hello {
		// Without a notch, the pointer pressed against the top edge of
		// the screen, about its middle, opens it.
		cx := n.screenX + n.winW/2
		inside = px >= cx-n.w0/2 && px <= cx+n.w0/2 && py >= n.screenY-slack && py <= n.screenY+1
	}
	changed := false
	if inside {
		if n.lastInside.IsZero() || now.Sub(n.lastInside) > 100*time.Millisecond {
			n.enteredAt = now
		}
		n.lastInside = now
		// A pointer passing by to the menu bar does not open it: one that
		// rests there does. While it greets it stays as it is, the pointer
		// on its button.
		if !n.open && !n.hello && now.Sub(n.enteredAt) >= 300*time.Millisecond {
			n.a.ps.pos.Set(n.a.pl.Position())
			n.open, changed = true, true
		}
	} else if n.open && now.Sub(n.lastInside) > 300*time.Millisecond {
		n.open, changed = false, true
	}
	pass := !n.hitsShape(px, py, w, h)
	if n.win == nil {
		n.passing = pass
		if changed {
			n.bump()
		}
		return // as in tests
	}
	if pass != n.passing {
		n.passing = pass
		n.win.SetIgnoreMouseEvents(pass)
	}
	if changed {
		n.bump()
	}
	n.pollAgain(inside)
}

// hitsShape lets clicks through the transparent part of the panel, including
// the invisible hover target and the space reserved for spring overshoot.
func (n *notch) hitsShape(px, py, w, h float32) bool {
	foot := float32(10)
	if n.width != nil {
		w, h = n.width.Peek(), n.height.Peek()
		foot += 18 * n.openness.Peek()
	}
	x := px - n.screenX - n.winW/2
	y := py - n.screenY
	if w < 1 || h < 1 || y < 0 || y > h || x < -w/2 || x > w/2 {
		return false
	}
	foot = min(foot, w/2, h/2)
	dx := max(0, x-(w/2-foot), -x-(w/2-foot))
	dy := max(0, y-(h-foot))
	return dx*dx+dy*dy <= foot*foot
}

// pollAgain polls again soon while the pointer is over the notch or it is
// open, for the times it rests and leaves; and, more slowly, while the app
// is active, when the pointer's moves outside its windows go unseen, or
// when they are never seen. Otherwise the next move polls.
func (n *notch) pollAgain(inside bool) {
	var d time.Duration
	switch {
	case inside || n.open:
		d = 33 * time.Millisecond
	case n.active || !n.watched:
		d = 100 * time.Millisecond
	}
	if d == 0 || n.polling {
		return
	}
	n.polling = true
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			n.polling = false
			n.poll()
		})
	})
}

// shape returns the outline of the housing grown to w×h: straight sides
// that flare into the top edge, and a rounded foot.
func shape(cx, w, h, flare, foot float32) *ui.Path {
	const k = 0.5523 // a quarter circle's control points
	l, r := cx-w/2, cx+w/2
	p := &ui.Path{}
	p.MoveTo(l-flare, 0)
	p.CubeTo(l-flare+flare*k, 0, l, flare-flare*k, l, flare)
	p.LineTo(l, h-foot)
	p.CubeTo(l, h-foot+foot*k, l+foot-foot*k, h, l+foot, h)
	p.LineTo(r-foot, h)
	p.CubeTo(r-foot+foot*k, h, r, h-foot+foot*k, r, h-foot)
	p.LineTo(r, flare)
	p.CubeTo(r, flare-flare*k, r+flare-flare*k, 0, r+flare, 0)
	p.Close()
	return p
}

func (n *notch) view() {
	c := ui.Current()
	n.init()
	a := n.a
	c.SetThemes(appThemes())
	c.Root().Style(style.Background(style.Transparent))

	springFor := func(open bool) ui.Animation {
		b := 0.28
		if !open {
			b = 0.12
		}
		return ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: b}}
	}
	openAnim := ui.NewAnimated(b2f(n.open), springFor(n.open))
	n.watchLyrics(openAnim)

	type notchTarget struct {
		w, h, w0, h0    float32
		open, hello     bool
		real, belowMenu bool
	}
	targetMemo := ui.NewMemo(func() notchTarget {
		n.rev.Get()
		a.ps.track.Get()
		a.settingsRev.Get()
		if a.settings.Notch && a.settings.NotchLyrics {
			n.lyricFrame.Get()
		}
		tw, th := n.target()
		return notchTarget{tw, th, n.w0, n.h0, n.open, n.hello, n.real, n.belowMenu}
	})
	initT := targetMemo.Peek()
	wAnim := ui.NewAnimated(initT.w, springFor(initT.open))
	hAnim := ui.NewAnimated(initT.h, springFor(initT.open))
	helloAnim := ui.NewAnimated(b2f(initT.hello), springFor(initT.open))
	n.width, n.height, n.openness = wAnim, hAnim, openAnim

	ui.Watch(targetMemo.Get, func(t, prev notchTarget) {
		sp := springFor(t.open)
		switch {
		case t.w0 != prev.w0 || t.h0 != prev.h0 || t.real != prev.real || t.belowMenu != prev.belowMenu:
			wAnim.Jump(t.w)
			hAnim.Jump(t.h)
		case t.open == prev.open && t.hello == prev.hello && t.w == prev.w && t.h != prev.h:
			hAnim.Animate(t.h, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut})
		default:
			wAnim.Animate(t.w, sp)
			hAnim.Animate(t.h, sp)
		}
		openAnim.Animate(b2f(t.open), sp)
		helloAnim.Animate(b2f(t.hello), sp)
	})

	wFn := func() float32 { return max(0, wAnim.Get()) }
	hFn := func() float32 { return max(0, hAnim.Get()) }
	footFn := func() float32 { return 10 + 18*openAnim.Get() }
	motion := ui.NewMemo(func() notchMotion {
		a.settingsRev.Get()
		n.rev.Get()
		s := &a.settings
		compact := s.Notch && (n.real || s.NotchVirtual)
		settled := openAnim.Settled()
		return notchMotion{
			progress: notchProgress(openAnim.Get()), greeting: notchProgress(helloAnim.Get()),
			width: wFn(), height: hFn(), housing: n.h0,
			compactWidth:  notchCompactWidth(n.w0, n.h0, compact && s.NotchActivity),
			activity:      compact && s.NotchActivity,
			lyrics:        s.Notch && s.NotchLyrics && !n.hello,
			compactLyrics: compact && s.NotchLyrics && !n.hello,
			inline:        !n.real && !n.belowMenu,
			compactRest:   !n.open && settled,
		}
	})
	cx := n.winW / 2

	stage := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	ui.Effect(func() {
		wAnim.Get()
		hAnim.Get()
		openAnim.Get()
		stage.Repaint()
	})
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		w := max(0, wAnim.Peek())
		h := max(0, hAnim.Peek())
		if w < 1 || h < 1 {
			return
		}
		open := openAnim.Peek()
		foot := min(10+18*open, w/2, h/2)
		flare := min(6+8*open, h/2)
		path := shape(r.X+cx, w, h, flare, foot)
		if open > 0.05 {
			p.Shadow(ui.Rect{X: r.X + cx - w/2, Y: r.Y + h - 40, W: w, H: 40}, foot, 0, 14, 30, -6, style.RGBA(0, 0, 0, 0.45*open))
		}
		p.FillPath(path, style.RGB(0, 0, 0))
	})

	stage.Children(func() {
		body := ui.Box().Style(
			style.Position(style.Absolute),
			style.Top(0),
			style.Left(func() style.Length { return style.Length(cx - wFn()/2) }),
			style.Width(func() style.Length { return style.Length(wFn()) }),
			style.Height(func() style.Length { return style.Length(hFn()) }),
			style.Overflow(style.Clip),
			style.TextColor(white),
			style.Dynamic(func() style.Attr {
				f := footFn()
				return style.Radius(0, 0, f, f)
			}),
		)
		body.Children(func() {
			ui.DynamicOn(func() *music.Track { return a.ps.track.Get() }, func(tr *music.Track) {
				if tr == nil {
					n.idle(openAnim, wFn)
					return
				}
				lyrics := ui.NewMemo(func() notchLyricLayout {
					return motion.Get().lyricLayout(n.lyricFrame.Get())
				})
				cover := ui.NewMemo(func() notchCoverFrame { return motion.Get().cover(lyrics.Get()) })
				ui.Show(func() bool { return cover.Get().opacity > 0 }, func() {
					n.sharedCover(tr, cover, motion)
				})
				ui.Show(func() bool {
					m := motion.Get()
					return (m.activity || m.greeting > 0.02) && m.progress < 0.98
				}, func() {
					ui.DynamicOn(n.housingHeight, func(h float32) {
						n.compactLevels(tr, openAnim, h)
					})
				})
				ui.Show(func() bool {
					return helloAnim.Get()*(1-openAnim.Get()) >= 0.02
				}, func() {
					n.helloRow(helloAnim, openAnim, wFn)
				})
				ui.Show(func() bool {
					return openAnim.Get() > 0.02
				}, func() {
					n.expanded(tr, motion, lyrics)
				})
				ui.Show(func() bool { return lyrics.Get().opacity > 0 }, func() {
					n.sharedLyrics(tr, motion, lyrics)
				})
			})
		})
	})

	ui.Watch(func() int { return a.ps.rev.Get() }, func(_, _ int) {
		a.syncWindows()
	})
}

// levels draws the music's levels in the cover's color.
func (n *notch) levels(tr *music.Track, w, h float32, count int) {
	a := n.a
	box := ui.Box().Style(style.Width(w), style.Height(h))
	key := sized(tr.Album.ImageURL, notchCoverPixels)
	ui.Effect(func() {
		a.art.watch(key, false)
		a.ps.playing.Get()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		color := style.RGB(255, 255, 255)
		if art := a.art.get(key, false); art != nil && !art.failed {
			color = art.tint.Mix(white, 0.35)
		}
		lv, live := a.pl.Levels()
		n.bars.step(p.Now(), lv, live)
		drawBars(p, r, &n.bars, count, color, 2.5)
		if live || n.bars.group(0, player.Bands) > 0.01 {
			p.AnimationFrameRate(24)
		}
	})
}

func (n *notch) expanded(tr *music.Track, motion *ui.Memo[notchMotion], lyrics *ui.Memo[notchLyricLayout]) {
	a := n.a
	a.watchPlaybackClock()
	col := ui.Column().Style(
		style.Position(style.Absolute),
		style.Top(func() style.Length { return style.Length(n.housingHeight() + notchOpenTop) }),
		style.Left(func() style.Length { return style.Length((motion.Get().width - notchOpenW) / 2) }),
		style.Width(notchOpenW),
		style.Padding(notchOpenPadding, notchOpenInset, 16, notchOpenInset),
		style.Gap(notchOpenGap),
		ui.LiveOpacity(func() float32 { return motion.Get().expandedOpacity() }),
		ui.LivePose(func() style.Transform { return style.Transform{Y: motion.Get().expandedShift()} }),
	)
	headerOpacity := ui.NewMemo(func() float32 {
		m, l := motion.Get(), lyrics.Get()
		if !l.shared {
			return 1
		}
		cover := m.expandedCover()
		bandEnd := cover.Y + cover.H + m.expandedShift()
		return notchProgress((l.bounds.Y - bandEnd) / notchOpenGap)
	})
	headerHidden := func() bool { return headerOpacity.Get() <= 0 }
	col.Children(func() {
		ui.Row().Style(style.Gap(14), style.Align(style.Center), ui.LiveOpacity(headerOpacity)).
			IgnoreInput(headerHidden).AccessHidden(headerHidden).Children(func() {
			ui.Box().Style(style.Width(notchCoverSize), style.Height(notchCoverSize), style.Shrink(0)).IgnoreInput(true)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(15), style.FontWeight(700), style.SingleLine(true))
				ui.Show(a.ps.loading.Get, func() {
					ui.Text(T("Buffering…")).Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
				}, func() {
					a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12.5), style.SingleLine(true))
				})
			})
			a.likeButton(tr, 17, white.Alpha(0.6)).Key("notch-like")
			n.levels(tr, 26, 22, 5)
		})
		ui.Show(func() bool {
			a.settingsRev.Get()
			return a.settings.Notch && a.settings.NotchLyrics && n.lyricFrame.Get().current.text != ""
		}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(notchExpandedLyricH-notchOpenGap), style.Shrink(0))
		})
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)), style.Width(30))
			a.scrubber(&n.scrub, white.Alpha(0.18), white.Alpha(0.9), 14, nil).Key("notch-scrub").Style(style.Grow(1))
			ui.Text(func() string { return "-" + clock(a.ps.dur.Get()-a.ps.pos.Get()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)), style.Width(34), style.TextAlign(style.End))
		})
		ui.Box().Style(style.Margin(-6, 0, 0, 0)).Children(func() {
			a.transport(white, white.Alpha(0.4), a.pal.accent, 20)
		})
	})
}

// helloRow says, under the housing, what the notch is, while it greets.
func (n *notch) helloRow(helloAnim, openAnim *ui.Animated, wFn func() float32) {
	a := n.a
	shownFn := func() float32 { return helloAnim.Get() * (1 - openAnim.Get()) }
	row := ui.Row().Style(
		style.Position(style.Absolute),
		style.Top(func() style.Length { return style.Length(n.housingHeight() + 2) }),
		style.Left(func() style.Length { return style.Length((wFn() - notchHelloW) / 2) }),
		style.Width(notchHelloW),
		style.Padding(6, 14, 14, 20),
		style.Gap(12),
		style.Align(style.Center),
		ui.LiveOpacity(func() float32 { return max(0, shownFn()*1.4-0.4) }),
		ui.LivePose(func() style.Transform { return style.Transform{Y: (1 - shownFn()) * -8} }),
	)
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(func() string {
				n.rev.Get()
				if n.real {
					return T("Control playback from the notch")
				}
				return T("Control playback from the top of the screen")
			}).Style(style.FontSize(13.5), style.FontWeight(700), style.SingleLine(true))
			ui.Text(func() string {
				n.rev.Get()
				if n.real {
					return T("Rest the pointer here to pause or skip")
				}
				return T("Move the pointer to the top center to pause or skip")
			}).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
		})
		b := ui.ButtonBase().Key("keep").Style(style.Padding(6, 14), style.Radius(999), style.Background(a.pal.accent)).FocusRing(false).Label(T("Turn On the Notch Player"))
		b.Children(func() { ui.Text(T("Turn On")).Style(style.FontSize(12.5), style.FontWeight(600)) })
		b.OnClick(func() {
			n.keep()
		})
	})
}

// idle is the notch with nothing to play: it opens on a way to the app.
func (n *notch) idle(openAnim *ui.Animated, wFn func() float32) {
	a := n.a
	ui.Show(func() bool { return openAnim.Get() >= 0.02 }, func() {
		ui.Row().Style(
			style.Position(style.Absolute),
			style.Top(func() style.Length { return style.Length(n.housingHeight() + 4) }),
			style.Left(func() style.Length { return style.Length((wFn() - notchIdleW) / 2) }),
			style.Width(notchIdleW),
			style.Padding(10, 20, 14, 20),
			style.Gap(12),
			style.Align(style.Center),
			ui.LiveOpacity(func() float32 { return max(0, openAnim.Get()*1.4-0.4) }),
		).Children(func() {
			ui.Box().Style(style.Width(36), style.Height(36), style.Radius(10), style.Background(a.pal.accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(white))
			})
			ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
				ui.Text(mygo.App.Name()).Style(style.FontSize(14), style.FontWeight(700))
				ui.Text(T("Not Playing")).Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)))
			})
			b := ui.ButtonBase().Key("open").Style(style.Padding(6, 14), style.Radius(999), style.Background(white.Alpha(0.14))).FocusRing(false)
			b.Children(func() { ui.Text(T("Open")).Style(style.FontSize(12.5), style.FontWeight(600)) })
			b.OnClick(func() {
				a.showMain()
			})
		})
	})
}

// syncWindows greets the notch when playback begins for the first time.
func (a *app) syncWindows() {
	pl := a.pl
	var id string
	if tr := pl.Current(); tr != nil {
		id = tr.Source + "\x00" + tr.ID
	}
	sig := playerSig{id, pl.Playing(), pl.Loading(), pl.Shuffle(), pl.Repeat(), a.volume.Peek(), a.nowPlaying.Peek(), pl.Err()}
	if sig != a.sig {
		a.sig = sig
		if sig.playing && !sig.loading && a.notch != nil {
			a.notch.greet()
		}
	}
}

type playerSig struct {
	track      string
	playing    bool
	loading    bool
	shuffle    bool
	repeat     player.RepeatMode
	volume     float64
	nowPlaying bool
	err        string
}
