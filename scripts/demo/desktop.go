package main

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// macOpacity shows the Mac in scene 1, and again as the end loops.
func macOpacity(t float64) float64 {
	if looping(t) {
		return prog(t, T.end-0.6, T.end)
	}
	return 1 - prog(t, T.s2[0]-0.45, T.s2[0]-0.05)
}

// pcOpacity shows the PC in scene 2.
func pcOpacity(t float64) float64 {
	return prog(t, T.s2[0]-0.1, T.s2[0]+0.3) * (1 - prog(t, T.end-T.swap, T.end-0.4))
}

// mac is scene 1's Mac: a browser waiting for the sign-in code.
func (v *vid) mac() {
	v.during(-1, T.s2[0], func() { v.macWindow() })
	v.during(T.end-0.6, T.end+1, func() { v.macWindow() })
}

func (v *vid) macWindow() {
	th := v.th
	ui.Column().Style(
		abs(macX, macY), s.Size(macW, macH), s.Radius(12), s.Background(th.win), s.BorderWidth(1), s.BorderColor(th.winEdge),
		s.Shadow(th.winShadow), s.Overflow(s.Clip),
		v.dyn(func(t float64) s.Attr {
			o := macOpacity(t)
			out := 0.0
			if !looping(t) {
				out = prog(t, T.s2[0]-0.45, T.s2[0]-0.05)
			}
			return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{X: f32(24 * out)}))
		}),
	).Children(func() {
		ui.Row().Style(s.Size(s.Fill, 40), s.Padding(0, 16), s.Gap(8), s.Align(s.Center),
			s.Background(th.winBar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.line)).Children(func() {
			for _, c := range []string{"#ff5f57", "#febc2e", "#28c840"} {
				ui.Box().Style(s.Size(12), s.Radius(6), s.Background(s.Hex(c)))
			}
			ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.MarginRight(52)).Children(func() {
				ui.Row().Style(s.Width(230), s.Height(24), s.Radius(7), s.Background(th.field), s.Gap(6), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
					ui.Icon(lockIcon).Style(s.Size(11), s.TextColor(th.faint))
					ui.Text("sign-in.acmebank.com").Style(s.FontSize(12), s.TextColor(th.muted))
				})
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(320), s.Padding(24), s.Gap(6), s.Radius(14), s.Background(th.surface),
				s.BorderWidth(1), s.BorderColor(th.line), s.Align(s.Center)).Children(func() {
				ui.Text("ACMEBANK").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.LetterSpacing(1.6), s.TextColor(th.faint))
				ui.Text("Two-factor verification").Style(s.FontSize(19), s.FontWeight(s.Bold), s.LetterSpacing(-0.3), s.TextColor(th.text))
				ui.Text("Enter the 6-digit code we sent to your phone.").Style(s.FontSize(12), s.TextColor(th.muted))
				ui.Row().Style(s.Gap(8), s.MarginTop(14), s.MarginBottom(16)).Children(func() {
					for i := range len(code) {
						v.codeBox(i)
					}
				})
				ui.Row().Style(s.Size(s.Fill, 36), s.Radius(8), s.Gap(6), s.Justify(s.Center), s.Align(s.Center),
					v.dyn(func(t float64) s.Attr {
						if t1(t) >= T.verified {
							return s.Background(th.ok)
						}
						return s.Background(th.fill)
					})).Children(func() {
					ui.DynamicOn(func() bool { return t1(v.t()) >= T.verified }, func(ok bool) {
						if ok {
							ui.Icon(checkIcon).Style(s.Size(15), s.TextColor(th.onFill))
							ui.Text("Verified").Style(s.FontSize(13), s.FontWeight(s.Weight(600)), s.TextColor(th.onFill))
							return
						}
						ui.Text("Verify").Style(s.FontSize(13), s.FontWeight(s.Weight(600)), s.TextColor(th.onFill))
					})
				})
				ui.Text("Signing you in…").Style(s.FontSize(11.5), s.TextColor(th.muted), s.MarginTop(4), v.dyn(func(t float64) s.Attr {
					return s.Opacity(f32(prog(t1(t), T.verified+0.2, T.verified+0.5)))
				}))
			})
		})
	})
}

// digitAt is when digit i lands after ⌘V.
func digitAt(i int) float64 { return T.paste1 + 0.08 + 0.045*float64(i) }

func (v *vid) codeBox(i int) {
	th := v.th
	ui.Row().Style(s.Size(38, 46), s.Radius(8), s.Background(th.win), s.Justify(s.Center), s.Align(s.Center),
		v.dyn(func(t float64) s.Attr {
			t = t1(t)
			switch {
			case t >= T.verified:
				return s.Of(s.BorderWidth(1.5), s.BorderColor(th.ok))
			case t >= digitAt(i):
				return s.Of(s.BorderWidth(1.5), s.BorderColor(th.accent.Alpha(0.7)))
			case i == 0 && t >= T.click1:
				return s.Of(s.BorderWidth(2), s.BorderColor(th.accent))
			}
			return s.Of(s.BorderWidth(1), s.BorderColor(th.fieldEdge))
		})).Children(func() {
		ui.Text(code[i:i+1]).Style(s.FontSize(20), s.FontWeight(s.Weight(600)), s.TextColor(th.text),
			v.dyn(func(t float64) s.Attr {
				in := outCubic(prog(t1(t), digitAt(i), digitAt(i)+0.18))
				return s.Of(s.Opacity(f32(in)), s.Pose(s.Transform{Y: f32(6 * (1 - in))}))
			}))
		// The caret in the first box, once it's clicked.
		ui.Box().Style(s.Position(s.Absolute), s.Size(1.5, 20), s.Background(th.text), v.dyn(func(t float64) s.Attr {
			t = t1(t)
			show := i == 0 && t >= T.click1 && t < digitAt(0) && math.Mod(t-T.click1, 1) < 0.55
			return s.Opacity(f32(on(show)))
		}))
	})
}

// Windows Terminal's Campbell colors.
var (
	termBg     = s.Hex("#0c0c0c")
	termFg     = s.Hex("#cccccc")
	termDim    = s.Hex("#767676")
	termYellow = s.Hex("#f9f1a5")
	termBlue   = s.Hex("#3b78ff")
	termAmber  = s.Hex("#c19c00")
	termRed    = s.Hex("#e74856")
	termSel    = s.RGBA(255, 255, 255, 0.3)
)

const (
	termFont, termLH = 12.0, 1.65
	termPadX         = 16.0
	termTop          = pcY + 36 + 14 // the first line's top
)

// selected is how much of errorLine is selected at t.
func selected(t float64) int {
	if t < T.selStart || t >= T.copy2+0.3 {
		return 0
	}
	return int(math.Round(prog(t, T.selStart, T.selEnd) * float64(len(errorLine))))
}

// pc is scene 2's Windows PC: a terminal showing an error.
func (v *vid) pc() {
	v.during(T.s2[0]-0.1, T.end-0.4, func() {
		th := v.th
		bar := s.Hex("#202020")
		tab := s.Hex("#2c2c2c")
		barText := s.Hex("#ffffff")
		if !th.dark {
			bar, tab, barText = s.Hex("#eeeeee"), s.Hex("#f9f9f9"), s.Hex("#1a1a1a")
		}
		ui.Column().Style(
			abs(pcX, pcY), s.Size(pcW, pcH), s.Radius(8), s.Background(termBg), s.BorderWidth(1), s.BorderColor(th.winEdge),
			s.Shadow(th.winShadow), s.Overflow(s.Clip),
			v.dyn(func(t float64) s.Attr {
				in := prog(t, T.s2[0]-0.1, T.s2[0]+0.3)
				return s.Of(s.Opacity(f32(pcOpacity(t))), s.Pose(s.Transform{X: f32(-24 * (1 - outCubic(in)))}))
			}),
		).Children(func() {
			ui.Row().Style(s.Size(s.Fill, 36), s.Padding(0, 0, 0, 8), s.Align(s.End), s.Background(bar)).Children(func() {
				ui.Row().Style(s.Width(170), s.Height(30), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Radius(6, 6, 0, 0), s.Background(tab)).Children(func() {
					ui.Text(">_").Style(s.FontSize(10.5), s.Font("Menlo"), s.FontWeight(s.Bold), s.TextColor(barText))
					ui.Text("PowerShell").Style(s.FontSize(12), s.TextColor(barText))
					ui.Spacer()
					ui.Text("✕").Style(s.FontSize(10), s.TextColor(barText.Alpha(0.6)))
				})
				ui.Text("+").Style(s.FontSize(15), s.TextColor(barText.Alpha(0.7)), s.Padding(0, 12), s.AlignSelf(s.Center))
				ui.Spacer()
				ui.Row().Style(s.AlignSelf(s.Stretch), s.Align(s.Center)).Children(func() {
					for _, g := range []string{"─", "☐", "✕"} {
						ui.Text(g).Style(s.Width(44), s.TextAlign(s.Center), s.FontSize(11), s.TextColor(barText.Alpha(0.8)))
					}
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Padding(14, termPadX), s.Font("Menlo"), s.FontSize(termFont), s.LineHeight(termLH)).Children(func() {
				prompt := func(cmd func()) {
					ui.RichText(func() {
						ui.Text("PS C:\\app> ").Style(s.TextColor(termFg))
						cmd()
					})
				}
				prompt(func() {
					ui.Text("kubectl").Style(s.TextColor(termYellow))
					ui.Text(" logs deploy/api ").Style(s.TextColor(termFg))
					ui.Text("--tail=4").Style(s.TextColor(termDim))
				})
				for i, l := range termLines {
					if i == 2 {
						ui.DynamicOn(func() int { return selected(v.t()) }, func(n int) { v.errorRow(l[0], n) })
						continue
					}
					level := termBlue
					if strings.HasPrefix(l[1], "WARN") {
						level = termAmber
					}
					ui.RichText(func() {
						ui.Text(l[0] + " ").Style(s.TextColor(termDim))
						ui.Text(l[1]).Style(s.TextColor(level))
						ui.Text(l[2]).Style(s.TextColor(termFg))
					})
				}
				prompt(func() {
					ui.Text("\u2007").Style(v.dyn(func(t float64) s.Attr {
						return s.TextBackground(termFg.Alpha(f32(on(math.Mod(t, 1) < 0.55))))
					}))
				})
			})
		})
	})
}

// errorRow is the line with errorLine, its first n bytes selected.
func (v *vid) errorRow(time string, n int) {
	runs := []struct {
		text string
		col  s.Color
	}{{"ERROR 502:", termRed}, {errorLine[len("ERROR 502:"):], termFg}}
	ui.RichText(func() {
		ui.Text(time + " ").Style(s.TextColor(termDim))
		for _, r := range runs {
			k := min(n, len(r.text))
			if k > 0 {
				ui.Text(r.text[:k]).Style(s.TextColor(r.col), s.TextBackground(termSel))
			}
			if k < len(r.text) {
				ui.Text(r.text[k:]).Style(s.TextColor(r.col))
			}
			n -= k
		}
	})
}
