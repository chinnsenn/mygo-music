//go:build !darwin

package app

func notchScreen() notchDisplayGeometry { return notchDisplayGeometry{} }

func raiseAboveMenuBar(handle uintptr) {}

func pinToTop(handle uintptr, centerX, topY, w, h float64) {}

func watchPointer(fn func()) (stop func(), ok bool) { return func() {}, false }
