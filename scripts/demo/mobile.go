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

func phoneShot(t float64) (float64, float64, float64) {
	return (viewH - 28) / phoneH, phoneX(t) + phoneW/2, phoneY + phoneH/2
}

func macShot(float64) (float64, float64, float64) {
	return (viewW - 32) / macW, macX + macW/2, macY + macH/2
}

func pcShot(float64) (float64, float64, float64) {
	return (viewW - 32) / pcW, pcX + pcW/2, pcY + pcH/2
}

// cuts are the camera's moves: at, how long, where to, and how far it
// pulls back on the way.
var cuts = []struct {
	at, d float64
	to    shot
	back  float64
}{
	{T.fly1, flight, macShot, 0.38},
	{T.s2[0] - 0.5, 0.8, pcShot, 0.15},
	{T.fly2, flight, phoneShot, 0.38},
}

func camera(t float64) (scale, cx, cy float64) {
	scale, cx, cy = phoneShot(t)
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
