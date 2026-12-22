//go:build darwin

package app

import "github.com/ebitengine/purego/objc"

type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}
type nsEdgeInsets struct{ Top, Left, Bottom, Right float64 }

// notchScreen takes the measurements and native anchor from the same screen.
func notchScreen() notchDisplayGeometry {
	s := menuBarScreen()
	if s == 0 {
		return notchDisplayGeometry{}
	}
	key := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "NSScreenNumber")
	number := s.Send(objc.RegisterName("deviceDescription")).Send(objc.RegisterName("objectForKey:"), key)
	frame := objc.Send[nsRect](s, objc.RegisterName("frame"))
	if frame.Size.W <= 0 || frame.Size.H <= 0 {
		return notchDisplayGeometry{}
	}
	g := notchDisplayGeometry{
		id:         int64(objc.Send[uint32](number, objc.RegisterName("unsignedIntValue"))),
		centerX:    frame.Origin.X + frame.Size.W/2,
		topY:       frame.Origin.Y + frame.Size.H,
		screenY:    float32(-frame.Origin.Y),
		positioned: true,
	}
	responds := objc.RegisterName("respondsToSelector:")
	safeSel := objc.RegisterName("safeAreaInsets")
	leftSel := objc.RegisterName("auxiliaryTopLeftArea")
	rightSel := objc.RegisterName("auxiliaryTopRightArea")
	safeOK := objc.Send[bool](s, responds, safeSel)
	leftOK := objc.Send[bool](s, responds, leftSel)
	rightOK := objc.Send[bool](s, responds, rightSel)
	var safeTop float64
	var left, right nsRect
	if safeOK {
		safeTop = objc.Send[nsEdgeInsets](s, safeSel).Top
	}
	if leftOK {
		left = objc.Send[nsRect](s, leftSel)
	}
	if rightOK {
		right = objc.Send[nsRect](s, rightSel)
	}
	g.housingW, g.housingH, _ = physicalNotchSize(frame, left, right, safeTop)
	g.clear = safeOK && leftOK && rightOK && safeTop == 0 && left.Size == (nsSize{}) && right.Size == (nsSize{})
	if g.housingH == 0 {
		g.menuH = menuBarHeight(s, g.topY)
	}
	return g
}

// physicalNotchSize takes obstruction evidence from the inset and the wings
// independently. A centered outline must reach past both inner wing edges.
func physicalNotchSize(frame, left, right nsRect, safeTop float64) (w, h float64, ok bool) {
	if safeTop > 0 {
		h = safeTop
	}
	center := frame.Origin.X + frame.Size.W/2
	top := frame.Origin.Y + frame.Size.H
	leftEnd := left.Origin.X + left.Size.W
	if left.Size.W > 0 && left.Size.H > 0 && left.Origin.X >= frame.Origin.X &&
		leftEnd < center && left.Origin.Y >= frame.Origin.Y && left.Origin.Y+left.Size.H == top {
		w, h = 2*(center-leftEnd), max(h, left.Size.H)
	}
	if right.Size.W > 0 && right.Size.H > 0 && right.Origin.X > center &&
		right.Origin.X+right.Size.W <= frame.Origin.X+frame.Size.W &&
		right.Origin.Y >= frame.Origin.Y && right.Origin.Y+right.Size.H == top {
		w, h = max(w, 2*(right.Origin.X-center)), max(h, right.Size.H)
	}
	return w, h, h > 0
}

func menuBarHeight(screen objc.ID, screenTop float64) float64 {
	v := objc.Send[nsRect](screen, objc.RegisterName("visibleFrame"))
	if h := screenTop - (v.Origin.Y + v.Size.H); h > 0 {
		return h
	}
	// With automatic hiding, visibleFrame can reach the screen edge.
	bar := objc.ID(objc.GetClass("NSStatusBar")).Send(objc.RegisterName("systemStatusBar"))
	return objc.Send[float64](bar, objc.RegisterName("thickness"))
}

// raiseAboveMenuBar puts a window above the menu bar, where the notch is,
// on every Space and over apps in full screen.
func raiseAboveMenuBar(handle uintptr) {
	win := objc.ID(handle)
	// MyGo makes every window titled, its title bar hidden, and AppKit
	// keeps titled windows below the menu bar: make this one borderless,
	// keeping its panel's style, which never activates the app.
	const nonactivatingPanel, fullSizeContentView = 1 << 7, 1 << 15
	win.Send(objc.RegisterName("setStyleMask:"), uint(nonactivatingPanel|fullSizeContentView))
	const mainMenuLevel = 24 // NSMainMenuWindowLevel
	win.Send(objc.RegisterName("setLevel:"), mainMenuLevel+3)
	// Joins all Spaces, stays as Spaces switch, full-screen auxiliary,
	// out of the window cycle.
	win.Send(objc.RegisterName("setCollectionBehavior:"), uint(1|1<<4|1<<8|1<<6))
	// Hover while another app is active: MyGo tracks the pointer only in
	// the active app, and the notch is always over another one.
	if view := surfaceView(win.Send(objc.RegisterName("contentView"))); view != 0 {
		const options = 0x01 | 0x02 | 0x04 | 0x80 | 0x200 // entered/exited, moved, cursor, always, visible rect
		area := objc.ID(objc.GetClass("NSTrackingArea")).Send(objc.RegisterName("alloc"))
		area = area.Send(objc.RegisterName("initWithRect:options:owner:userInfo:"), nsRect{}, uint(options), view, objc.ID(0))
		view.Send(objc.RegisterName("addTrackingArea:"), area)
	}
}

// surfaceView finds the view MyGo draws native UI in.
func surfaceView(v objc.ID) objc.ID {
	if v == 0 {
		return 0
	}
	if objc.Send[bool](v, objc.RegisterName("isKindOfClass:"), objc.GetClass("MyGoSurfaceView")) {
		return v
	}
	subs := v.Send(objc.RegisterName("subviews"))
	for i := range objc.Send[uint](subs, objc.RegisterName("count")) {
		if found := surfaceView(subs.Send(objc.RegisterName("objectAtIndex:"), i)); found != 0 {
			return found
		}
	}
	return 0
}

// pinToTop uses the AppKit anchor measured with the layout geometry.
func pinToTop(handle uintptr, centerX, topY, w, h float64) {
	r := nsRect{nsPoint{centerX - w/2, topY - h}, nsSize{w, h}}
	objc.ID(handle).Send(objc.RegisterName("setFrame:display:"), r, true)
}

// menuBarScreen returns the screen with the menu bar: the first.
func menuBarScreen() objc.ID {
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	if objc.Send[uint](screens, objc.RegisterName("count")) == 0 {
		return 0
	}
	return screens.Send(objc.RegisterName("objectAtIndex:"), uint(0))
}

// watchPointer calls fn on the main thread as the pointer moves, over this
// app's windows or another's, until stop is called.
func watchPointer(fn func()) (stop func(), ok bool) {
	// mouse moved, and left, right and other mouse dragged
	const mask = uint64(1<<5 | 1<<6 | 1<<7 | 1<<27)
	events := objc.ID(objc.GetClass("NSEvent"))
	global := objc.NewBlock(func(_ objc.Block, _ objc.ID) { fn() })
	local := objc.NewBlock(func(_ objc.Block, ev objc.ID) objc.ID { fn(); return ev })
	g := events.Send(objc.RegisterName("addGlobalMonitorForEventsMatchingMask:handler:"), mask, global)
	l := events.Send(objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:"), mask, local)
	g.Send(objc.RegisterName("retain"))
	l.Send(objc.RegisterName("retain"))
	return func() {
		for _, m := range []objc.ID{g, l} {
			if m != 0 {
				events.Send(objc.RegisterName("removeMonitor:"), m)
				m.Send(objc.RegisterName("release"))
			}
		}
		global.Release()
		local.Release()
	}, g != 0 && l != 0
}
