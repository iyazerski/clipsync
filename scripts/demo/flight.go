package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A hop is a clip crossing from one device to the other, sealed on the
// way: its text turns to noise in the middle and back when it lands.
type hop struct {
	at   float64
	text string
	from func(t float64) (float64, float64)
	to   func(t float64) (float64, float64)
}

var hops = []hop{
	{T.fly1, code,
		func(t float64) (float64, float64) { return onPhone(t, screenW/2, tileY) },
		func(float64) (float64, float64) { return macX + macW/2, macY + 132 }},
	{T.fly2, "ERROR 502: gateway timeout…",
		func(float64) (float64, float64) { return pcX + termPadX + 34*charW, termTop + 3.5*termFont*termLH },
		func(t float64) (float64, float64) { return onPhone(t, screenW/2, screenH*0.42) }},
}

// charW is the width of one Menlo character in the terminal.
const charW = termFont * 0.602

const noise = "7Kq#x9Zf@2mVb&Lp4Rw%Yt8Hn"

func (v *vid) flights() {
	th := v.th
	for _, h := range hops {
		v.during(h.at-0.05, h.at+flight+0.1, func() {
			ui.Row().Style(abs(0, 0), s.Height(34), s.Padding(0, 14, 0, 12), s.Gap(8), s.Align(s.Center), s.Radius(17),
				s.Background(th.fill), s.Shadow(th.chipShadow),
				v.dyn(func(t float64) s.Attr {
					p := prog(t, h.at, h.at+flight)
					e := inOutCubic(p)
					ax, ay := h.from(t)
					bx, by := h.to(t)
					// A quadratic curve that rises over the gap.
					cx, cy := (ax+bx)/2, math.Min(ay, by)-110
					x := (1-e)*(1-e)*ax + 2*(1-e)*e*cx + e*e*bx
					y := (1-e)*(1-e)*ay + 2*(1-e)*e*cy + e*e*by
					o := math.Min(prog(p, 0, 0.12), 1-prog(p, 0.88, 1))
					scale := 0.85 + 0.15*math.Sin(math.Pi*p)
					return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{X: f32(x), Y: f32(y), XPercent: -50, YPercent: -50, Scale: f32(scale)}))
				})).Children(func() {
				ui.Icon(lockIcon).Style(s.Size(14), s.TextColor(th.onFill))
				ui.Text(func() string { return sealed(h.text, prog(v.t(), h.at, h.at+flight), v.f.Index()) }).
					Style(s.FontSize(13), s.Font("Menlo"), s.FontWeight(s.Bold), s.TextColor(th.onFill))
			})
		})
	}
}

// sealed is text as it travels at p: plain at both ends and noise in
// between, changing every few frames.
func sealed(text string, p float64, frame int) string {
	if p < 0.2 || p > 0.8 {
		return text
	}
	b := []byte(text)
	for i := range b {
		if b[i] != ' ' {
			b[i] = noise[(i*7+frame/4*13)%len(noise)]
		}
	}
	return string(b)
}
