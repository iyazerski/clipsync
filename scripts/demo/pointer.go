package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Where the pointer goes on the computers, in stage DIPs, checked
// against stills (go run ./scripts/demo -stills …).
const (
	linkW        = float64(len(link)) * 6.54 // the link's width at 12 DIPs
	selAX, selAY = termLeft + 9*charW, termTop + 3.5*termFont*termLH
	selBX        = selAX + float64(len(errorLine))*charW
)

// move takes the pointer to x, y, arriving at at. A click presses there,
// and a drag goes from the move before at an even pace, as a selection does.
type move struct {
	at, x, y    float64
	click, drag bool
}

// The pointer shows on the Air, then on the Pro, then on the PC.
var (
	airMoves = []move{
		{at: 0.5, x: airX + 290, y: airY + 215},
		{at: T.sel1Start, x: linkX, y: linkY + linkH/2, click: true},
		{at: T.sel1End, x: linkX + linkW, y: linkY + linkH/2, drag: true},
		{at: T.copy1 + 0.6, x: linkX + linkW + 20, y: linkY + 60},
	}
	proMoves = []move{
		{at: T.fly1 + flight, x: proX + 290, y: proY + 215},
		{at: T.click1, x: fieldCX - 30, y: fieldCY, click: true},
		{at: T.loaded + 0.6, x: fieldCX + 80, y: proY + 205},
	}
	pcMoves = []move{
		{at: T.s2[0] + 0.4, x: pcX + 340, y: pcY + 250},
		{at: T.selStart, x: selAX, y: selAY, click: true},
		{at: T.selEnd, x: selBX, y: selAY, drag: true},
		{at: T.copy2 + 0.8, x: selBX + 20, y: selAY + 60},
	}
)

func pointerAt(moves []move, t float64) (x, y, press float64) {
	x, y = moves[0].x, moves[0].y
	for i := 1; i < len(moves); i++ {
		m, from := moves[i], moves[i-1]
		d := math.Min(m.at-from.at, 0.35+math.Min(0.4, math.Hypot(m.x-from.x, m.y-from.y)/1400))
		if m.drag {
			d = m.at - from.at
		}
		if t < m.at-d {
			break
		}
		p := prog(t, m.at-d, m.at)
		if !m.drag {
			p = inOutCubic(p)
		}
		x, y = lerp(from.x, m.x, p), lerp(from.y, m.y, p)
		if m.click && t >= m.at {
			press = math.Max(press, 1-prog(t, m.at, m.at+0.4))
		}
	}
	return x, y, press
}

var arrow = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><path d="M8.2 4.6v17.2l4-3.9 2.6 6.1 3-1.3-2.6-6h5.7z" fill="#000" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>`))

func (v *vid) pointer() {
	for _, p := range []struct {
		moves []move
		a, b  float64
	}{
		{airMoves, airMoves[0].at - 0.3, airMoves[len(airMoves)-1].at},
		{proMoves, proMoves[0].at - 0.3, proMoves[len(proMoves)-1].at},
		{pcMoves, pcMoves[0].at - 0.3, pcMoves[len(pcMoves)-1].at},
	} {
		v.during(p.a, p.b+0.3, func() {
			opacity := func(t float64) float64 { return fade(t, p.a, p.b, 0.3) }
			ui.Box().Style(s.Position(s.Absolute), s.Size(26), s.Radius(13), s.BorderWidth(1.5), v.dyn(func(t float64) s.Attr {
				x, y, press := pointerAt(p.moves, t)
				return s.Of(s.Left(f32(x-13)), s.Top(f32(y-13)), s.BorderColor(v.th.accent.Alpha(f32(0.7*press))),
					s.Background(v.th.accent.Alpha(f32(0.14*press))), s.Pose(s.Transform{Scale: f32(0.3 + 0.9*(1-press))}))
			}))
			ui.Icon(arrow).Style(s.Position(s.Absolute), s.Size(20), v.dyn(func(t float64) s.Attr {
				x, y, press := pointerAt(p.moves, t)
				squeeze := 1 - 0.12*math.Sin(math.Min(1, (1-press)*3)*math.Pi)*on(press > 0)
				return s.Of(s.Left(f32(x-8.2*20/28)), s.Top(f32(y-4.6*20/28)), s.Opacity(f32(opacity(t))),
					s.Pose(s.Transform{Scale: f32(squeeze), OriginX: s.Frac(0.29), OriginY: s.Frac(0.16)}))
			}))
		})
	}
}

// tap is a finger on the phone's screen, at screen DIPs.
type tap struct {
	at, x, y float64
}

var taps = []tap{
	{T.fieldTap, fieldX, fieldY},
	{T.chipTap, sugX, sugY},
	{T.sendTap, sendX, sendY},
}

// touches shows each tap as Android's "Show taps" does.
func (v *vid) touches() {
	th := v.th
	ink := s.RGBA(120, 120, 130, 1)
	if th.dark {
		ink = s.RGBA(230, 230, 235, 1)
	}
	for _, k := range taps {
		end := k.at + 0.5
		v.during(k.at-0.05, end, func() {
			x, y := onPhone(k.x, k.y)
			ui.Box().Style(abs(x-17, y-17), s.Size(34), s.Radius(17), s.Background(ink.Alpha(0.35)),
				s.BorderWidth(1.5), s.BorderColor(ink.Alpha(0.55)),
				v.dyn(func(t float64) s.Attr {
					in := outCubic(prog(t, k.at-0.05, k.at+0.05))
					o := math.Min(in, 1-prog(t, end-0.25, end))
					return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Scale: f32(0.7 + 0.3*in)}))
				}))
		})
	}
}
