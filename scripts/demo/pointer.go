package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Where the pointer goes on the computers, in stage DIPs, checked
// against stills (go run ./scripts/demo -stills …).
const (
	box1X, box1Y = macX + 125.0, macY + 211.0 // the first box of the code
	selAX, selAY = pcX + termPadX + 9*charW, termTop + 3.5*termFont*termLH
	selBX        = selAX + float64(len(errorLine))*charW
)

// move takes the pointer to x, y, arriving at at. A click presses there,
// and a drag goes from the move before at an even pace, as a selection does.
type move struct {
	at, x, y    float64
	click, drag bool
}

// The pointer shows on the Mac, then on the PC.
var (
	macMoves = []move{
		{at: T.fly1 + flight, x: macX + 340, y: macY + 300},
		{at: T.click1, x: box1X, y: box1Y, click: true},
		{at: T.verified + 0.6, x: box1X + 230, y: box1Y + 125},
	}
	pcMoves = []move{
		{at: T.s2[0] + 0.4, x: pcX + 300, y: pcY + 260},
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
		{macMoves, macMoves[0].at - 0.3, macMoves[len(macMoves)-1].at},
		{pcMoves, pcMoves[0].at - 0.3, pcMoves[len(pcMoves)-1].at},
	} {
		v.during(p.a, p.b+0.3, func() {
			opacity := func(t float64) float64 { return fade(t, p.a, p.b, 0.3) }
			ui.Box().Style(s.Position(s.Absolute), s.Size(36), s.Radius(18), s.BorderWidth(2), v.dyn(func(t float64) s.Attr {
				x, y, press := pointerAt(p.moves, t)
				return s.Of(s.Left(f32(x-18)), s.Top(f32(y-18)), s.BorderColor(v.th.accent.Alpha(f32(0.7*press))),
					s.Background(v.th.accent.Alpha(f32(0.14*press))), s.Pose(s.Transform{Scale: f32(0.3 + 0.9*(1-press))}))
			}))
			ui.Icon(arrow).Style(s.Position(s.Absolute), s.Size(28), v.dyn(func(t float64) s.Attr {
				x, y, press := pointerAt(p.moves, t)
				squeeze := 1 - 0.12*math.Sin(math.Min(1, (1-press)*3)*math.Pi)*on(press > 0)
				return s.Of(s.Left(f32(x-8.2)), s.Top(f32(y-4.6)), s.Opacity(f32(opacity(t))),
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
	{T.copyTap, copyChipX, copyChipY},
	{T.shadeDown - 0.05, screenW / 2, 6}, // the swipe down starts at the top edge
	{T.tileTap, tileX, tileY},
	{T.fieldTap, fieldX, fieldY},
	{T.chipTap, sugX, sugY},
	{T.sendTap, sendX, sendY},
}

// touches shows each tap as Android's "Show taps" does, and the swipe that
// pulls Quick Settings down.
func (v *vid) touches() {
	th := v.th
	ink := s.RGBA(120, 120, 130, 1)
	if th.dark {
		ink = s.RGBA(230, 230, 235, 1)
	}
	for i, k := range taps {
		swipe := i == 1
		end := k.at + 0.5
		if swipe {
			end = T.shadeDown + 0.45
		}
		v.during(k.at-0.05, end, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Size(34), s.Radius(17), s.Background(ink.Alpha(0.35)),
				s.BorderWidth(1.5), s.BorderColor(ink.Alpha(0.55)),
				v.dyn(func(t float64) s.Attr {
					y := k.y
					if swipe {
						y = lerp(k.y, 220, outCubic(prog(t, T.shadeDown, T.shadeDown+0.4)))
					}
					x, yy := onPhone(t, k.x, y)
					in := outCubic(prog(t, k.at-0.05, k.at+0.05))
					o := math.Min(in, 1-prog(t, end-0.25, end))
					return s.Of(s.Left(f32(x-17)), s.Top(f32(yy-17)), s.Opacity(f32(o)), s.Pose(s.Transform{Scale: f32(0.7 + 0.3*in)}))
				}))
		})
	}
}
