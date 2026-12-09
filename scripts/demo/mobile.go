package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The phone cut puts the caption above the scene and moves a camera over
// the desktop stage, close on whichever device is in use. It pulls back
// while a clip crosses, so both ends are in view.
const (
	mobileW, mobileH = 580, 640 // DIPs, drawn at 2x
	captionH         = 170
	viewW, viewH     = mobileW, mobileH - captionH
)

func (v *vid) stageMobile() {
	th := v.th
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(th.bg)).Children(func() {
		for i, c := range captions {
			ui.Column().Style(abs(28, 0), s.Width(mobileW-56), s.Height(captionH), s.Justify(s.Center), v.captionMotion(i)).Children(func() {
				v.progress(i, s.MarginBottom(16))
				ui.Text(c.title1+" "+c.title2).Style(s.FontSize(30), s.FontWeight(s.Weight(750)), s.LetterSpacing(-0.8), s.LineHeight(1.1), s.TextColor(th.text))
				ui.Text(c.body).Style(s.MarginTop(10), s.FontSize(16), s.LineHeight(1.45), s.TextColor(th.muted))
			})
		}
		ui.Box().Style(abs(0, captionH), s.Size(viewW, viewH), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(abs(0, 0), s.Size(stageW, stageH), v.dyn(func(t float64) s.Attr {
				scale, cx, cy := camera(t)
				return s.Pose(s.Transform{X: f32(viewW/2 - cx*scale), Y: f32(viewH/2 - cy*scale), Scale: f32(scale), OriginX: s.Frac(0), OriginY: s.Frac(0)})
			})).Children(v.devices)
		})
		v.keys(24, mobileH-24-46)
	})
}

// A shot is where the camera looks at t: its zoom and the stage point at
// the view's center.
type shot func(t float64) (scale, cx, cy float64)

// fit is a shot that fills the view with a w by h box at x, y, with
// room for its label above.
func fit(x, y, w, h float64) shot {
	return func(float64) (float64, float64, float64) {
		scale := math.Min((viewW-32)/w, (viewH-24)/(h+28))
		return scale, x + w/2, y - 14 + h/2
	}
}

var (
	airShot   = fit(airX-baseOver, airY, lidW(macSW)+2*baseOver, lidH(macSH)+baseH)
	proShot   = fit(proX-baseOver, proY, lidW(macSW)+2*baseOver, lidH(macSH)+baseH)
	pcShot    = fit(pcX-baseOver, pcY, lidW(pcSW)+2*baseOver, lidH(pcSH)+baseH)
	phoneShot = fit(phoneX, phoneY, phoneW, phoneH)
)

// cuts are the camera's moves: at, how long, where to, and how far it
// pulls back on the way.
var cuts = []struct {
	at, d float64
	to    shot
	back  float64
}{
	{T.fly1, flight, proShot, 0.38},
	{T.s2[0] - 0.5, 0.8, pcShot, 0.15},
	{T.fly2, flight, phoneShot, 0.38},
	{T.end - T.swap, T.swap, airShot, 0.1},
}

func camera(t float64) (scale, cx, cy float64) {
	scale, cx, cy = airShot(t)
	for _, c := range cuts {
		if t < c.at {
			break
		}
		p := inOutCubic(prog(t, c.at, c.at+c.d))
		s2, x2, y2 := c.to(t)
		scale = lerp(scale, s2, p) * (1 - c.back*math.Sin(math.Pi*p))
		cx, cy = lerp(cx, x2, p), lerp(cy, y2, p)
	}
	return scale, cx, cy
}
