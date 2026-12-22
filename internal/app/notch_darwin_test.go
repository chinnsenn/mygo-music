//go:build darwin

package app

import "testing"

// A usable top inset or a single valid wing keeps compact lyrics below the housing.
func TestNotchPhysicalEvidence(t *testing.T) {
	frame := nsRect{nsPoint{-1800, 523}, nsSize{1800, 1169}}
	left := nsRect{nsPoint{-1800, 1654}, nsSize{790, 38}}
	right := nsRect{nsPoint{-790, 1654}, nsSize{790, 38}}
	for _, tc := range []struct {
		name        string
		left, right nsRect
		safe, w, h  float64
	}{
		{name: "inset only", safe: 38, h: 38},
		{name: "left wing only", left: left, w: 220, h: 38},
		{name: "right wing only", right: right, w: 220, h: 38},
		{name: "no inset", left: left, right: right, w: 220, h: 38},
		{name: "deeper inset", left: left, right: right, safe: 40, w: 220, h: 40},
		{name: "unobstructed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h, ok := physicalNotchSize(frame, tc.left, tc.right, tc.safe)
			if w != tc.w || h != tc.h || ok != (tc.h > 0) {
				t.Fatalf("housing %v x %v, present %v, want %v x %v", w, h, ok, tc.w, tc.h)
			}
		})
	}
}
