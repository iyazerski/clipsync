package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Spots on the phone's screen, in screen DIPs from its top left corner.
const (
	copyChipX, copyChipY = 66.0, 214.0
	tileX, tileY         = 110.0, 147.0
	fieldX, fieldY       = 92.0, screenH - 34.0
	kbH                  = 186.0
	sugX, sugY           = 104.0, screenH - kbH + 22.0
	sendX, sendY         = screenW - 34.0, screenH - kbH - 34.0
	shadeH               = 236.0
)

// onPhone is a spot on the screen in stage DIPs at t.
func onPhone(t, x, y float64) (float64, float64) {
	return phoneX(t) + bezel + x, phoneY + bezel + y
}

func (v *vid) phone() {
	th := v.th
	frame := s.Hex("#1d1f24")
	if th.dark {
		frame = s.Hex("#2a2d34")
	}
	ui.Box().Style(abs(0, phoneY), s.Size(phoneW, phoneH), s.Radius(40), s.Background(frame), s.Padding(bezel),
		s.Shadow(th.winShadow), v.dyn(func(t float64) s.Attr { return s.Left(f32(phoneX(t))) })).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(32), s.Background(th.screen), s.Overflow(s.Clip)).Children(func() {
			// Scene 1's screen until the phone crosses, scene 2's after,
			// and scene 1's again as it comes back.
			// One screen fades out before the next fades in.
			first := func(t float64) float64 {
				if looping(t) {
					return prog(t, T.end-0.4, T.end-0.1)
				}
				return 1 - prog(t, T.s2[0]-0.4, T.s2[0]-0.15)
			}
			second := func(t float64) float64 {
				return math.Min(prog(t, T.s2[0]-0.1, T.s2[0]+0.2), 1-prog(t, T.end-0.75, T.end-0.45))
			}
			v.during(-1, T.s2[0]-0.15, func() { v.layer(first, v.messages) })
			v.during(T.end-0.4, T.end+1, func() { v.layer(first, v.messages) })
			v.during(T.s2[0]-0.1, T.end-0.45, func() { v.layer(second, v.chatScreen) })
			v.statusBar()
		})
	})
}

func (v *vid) layer(opacity func(t float64) float64, body func()) {
	ui.Box().Style(full, v.dyn(func(t float64) s.Attr { return s.Opacity(f32(opacity(t))) })).Children(body)
}

func (v *vid) statusBar() {
	th := v.th
	ui.Row().Style(abs(0, 0), s.Size(screenW, 30), s.Padding(0, 20), s.Align(s.Center), s.TextColor(th.text)).Children(func() {
		ui.Text("9:41").Style(s.FontSize(11.5), s.FontWeight(s.Weight(600)))
		ui.Spacer()
		ui.Text("5G  92%").Style(s.FontSize(10.5), s.FontWeight(s.Medium))
	})
	ui.Box().Style(abs(screenW/2-5, 10), s.Size(10), s.Radius(5), s.Background(s.Hex("#000000")))
}

// header is an app bar with a back arrow, an avatar and a name.
func (v *vid) header(initial, color, name, sub string, subColor s.Color) {
	th := v.th
	ui.Row().Style(abs(0, 30), s.Size(screenW, 50), s.Padding(0, 10), s.Gap(8), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.line)).Children(func() {
		ui.Icon(backIcon).Style(s.Size(18), s.TextColor(th.muted))
		ui.Row().Style(s.Size(30), s.Radius(15), s.Background(s.Hex(color)), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Text(initial).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
		})
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(s.Weight(650)), s.TextColor(th.text))
			ui.Text(sub).Style(s.FontSize(10.5), s.TextColor(subColor))
		})
	})
}

// messages is scene 1's phone: the bank's text with its code.
func (v *vid) messages() {
	th := v.th
	v.header("A", "#2563eb", "AcmeBank", "Text message", th.faint)
	ui.Column().Style(abs(12, 92), s.Width(screenW-24), s.Gap(8)).Children(func() {
		ui.Text("Today · 9:41").Style(s.AlignSelf(s.Center), s.FontSize(10.5), s.TextColor(th.faint), s.MarginBottom(4))
		ui.Box().Style(s.MaxWidth(184), s.Padding(10, 12), s.Radius(6, 18, 18, 18), s.Background(th.bubble)).Children(func() {
			ui.RichText(func() {
				ui.Text("Your AcmeBank sign-in code is ")
				ui.Text("849 217").Style(s.FontWeight(s.Bold))
				ui.Text(". It expires in 5 minutes.")
			}).Style(s.FontSize(13), s.LineHeight(1.42), s.TextColor(th.text))
		})
		ui.Row().Style(s.AlignSelf(s.Start), s.Height(30), s.Padding(0, 12), s.Gap(6), s.Align(s.Center), s.Radius(15),
			s.BorderWidth(1), s.BorderColor(th.fieldEdge),
			v.dyn(func(t float64) s.Attr {
				t = t1(t)
				p := fade(t, T.copyTap-0.05, T.copyTap+0.25, 0.1)
				return s.Background(th.accent.Alpha(f32(0.16 * p)))
			})).Children(func() {
			ui.Icon(copyIcon).Style(s.Size(13), s.TextColor(th.accent))
			ui.Text("Copy "+code).Style(s.FontSize(12), s.FontWeight(s.Weight(600)), s.TextColor(th.accent))
		})
	})
	v.composer("Text message", nil)

	// Android's clipboard preview, in the bottom left corner.
	ui.Column().Style(abs(12, screenH-136), s.Width(108), s.Padding(8, 10), s.Gap(4), s.Radius(14),
		s.Background(th.win), s.BorderWidth(1), s.BorderColor(th.line), s.Shadow(th.chipShadow),
		v.dyn(func(t float64) s.Attr {
			t = t1(t)
			in := outCubic(prog(t, T.copyTap+0.15, T.copyTap+0.4))
			o := math.Min(in, 1-prog(t, T.shadeDown-0.3, T.shadeDown))
			return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Y: f32(10 * (1 - in))}))
		})).Children(func() {
		ui.Text("Copied").Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(th.faint))
		ui.Text(code).Style(s.FontSize(15), s.Font("Menlo"), s.FontWeight(s.Bold), s.TextColor(th.text))
	})

	v.quickSettings()
	v.toast("Sent to your computers", func(t float64) float64 {
		return fade(t1(t), T.shadeUp+0.2, T.shadeUp+1.8, 0.2)
	})
}

// shadeOpen is how far Quick Settings is pulled down at scene 1's t.
func shadeOpen(t float64) float64 {
	return math.Min(outCubic(prog(t, T.shadeDown, T.shadeDown+0.4)), 1-inOutCubic(prog(t, T.shadeUp, T.shadeUp+0.35)))
}

func (v *vid) quickSettings() {
	th := v.th
	ui.Box().Style(full, s.Background(s.RGBA(0, 0, 0, 1)), v.dyn(func(t float64) s.Attr {
		return s.Opacity(f32(0.35 * shadeOpen(t1(t))))
	}))
	ui.Column().Style(abs(0, 0), s.Size(screenW, shadeH), s.Padding(34, 12, 0, 12), s.Gap(8), s.Radius(0, 0, 26, 26),
		s.Background(th.shade), v.dyn(func(t float64) s.Attr {
			return s.Pose(s.Transform{Y: f32(-(shadeH + 30) * (1 - shadeOpen(t1(t))))})
		})).Children(func() {
		ui.Text("Tue, Dec 9").Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(th.muted), s.MarginBottom(4), s.MarginLeft(4))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			v.smallTile(wifiIcon, true)
			v.smallTile(btIcon, true)
			v.smallTile(moonIcon, false)
			v.smallTile(torchIcon, false)
		})
		v.tile(tileIcon, "Send clipboard", "clipsync", func(t float64) float64 {
			return fade(t1(t), T.tileTap-0.05, T.tileTap+0.35, 0.12)
		})
		// The brightness slider.
		ui.Box().Style(s.Size(s.Fill, 30), s.Radius(15), s.Background(th.tile), s.MarginTop(4), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Size(120, 30), s.Radius(15), s.Background(th.fill.Alpha(0.85)))
		})
		ui.Box().Style(s.AlignSelf(s.Center), s.Size(34, 4), s.Radius(2), s.Background(th.faint.Alpha(0.6)), s.MarginTop(12))
	})
}

// smallTile is a Quick Settings tile that shows only its icon.
func (v *vid) smallTile(svg *ui.SVG, active bool) {
	th := v.th
	bg, fg := th.tile, th.text
	if active {
		bg, fg = th.fill, th.onFill
	}
	ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(50), s.Radius(25), s.Justify(s.Center), s.Align(s.Center), s.Background(bg)).Children(func() {
		ui.Icon(svg).Style(s.Size(18), s.TextColor(fg))
	})
}

// tile is a large Quick Settings tile. pressed lights it up while it is
// tapped.
func (v *vid) tile(svg *ui.SVG, label, sub string, pressed func(t float64) float64) {
	th := v.th
	ui.Row().Style(s.Size(s.Fill, 54), s.Padding(0, 18), s.Gap(12), s.Align(s.Center), s.Radius(27),
		v.dyn(func(t float64) s.Attr {
			p := pressed(t)
			return s.Of(s.Background(th.tile.Mix(th.fill, f32(p))), s.TextColor(th.text.Mix(th.onFill, f32(p))))
		})).Children(func() {
		ui.Icon(svg).Style(s.Size(19), s.NoShrink(true))
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Weight(600)))
			ui.Text(sub).Style(s.FontSize(10.5), s.Opacity(0.7))
		})
	})
}

// toast is an Android toast with clipsync's icon, shown by opacity.
func (v *vid) toast(text string, opacity func(t float64) float64) {
	th := v.th
	fg := s.Hex("#ffffff")
	if th.dark {
		fg = s.Hex("#14171d")
	}
	ui.Row().Style(abs(0, screenH-92), s.Width(screenW), s.Justify(s.Center),
		v.dyn(func(t float64) s.Attr {
			o := opacity(t)
			return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Y: f32(6 * (1 - o))}))
		})).Children(func() {
		ui.Row().Style(s.Height(32), s.Padding(0, 12, 0, 6), s.Gap(7), s.Align(s.Center), s.Radius(16), s.Background(th.toast)).Children(func() {
			ui.Icon(appIcon).Style(s.Size(20))
			ui.Text(text).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(fg))
		})
	})
}

// composer is a phone app's message field at the bottom. lift moves it up
// with the keyboard, and text is what it holds, or nil for its
// placeholder.
func (v *vid) composer(placeholder string, text func(t float64) string) {
	th := v.th
	ui.Row().Style(s.Position(s.Absolute), s.Left(10), s.Bottom(14), s.Width(screenW-20), s.Gap(8), s.Align(s.End),
		v.dyn(func(t float64) s.Attr {
			if text == nil {
				return s.Pose(s.Transform{})
			}
			return s.Pose(s.Transform{Y: f32(-kbH * keyboardUp(t))})
		})).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinHeight(40), s.Padding(9, 14), s.Align(s.Center), s.Radius(20), s.Background(th.field)).Children(func() {
			if text == nil {
				ui.Text(placeholder).Style(s.FontSize(12.5), s.TextColor(th.faint))
				return
			}
			ui.DynamicOn(func() string { return text(v.t()) }, func(txt string) {
				if txt == "" {
					ui.Text(placeholder).Style(s.FontSize(12.5), s.TextColor(th.faint))
					return
				}
				ui.Text(txt).Style(s.FontSize(11), s.Font("Menlo"), s.LineHeight(1.4), s.TextColor(th.text))
			})
		})
		ui.Row().Style(s.Size(40), s.Radius(20), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true),
			v.dyn(func(t float64) s.Attr {
				if text != nil && text(t) != "" {
					return s.Of(s.Background(th.fill), s.TextColor(th.onFill))
				}
				return s.Of(s.Background(th.field), s.TextColor(th.faint))
			})).Children(func() {
			ui.Icon(sendIcon).Style(s.Size(17))
		})
	})
}

// keyboardUp is how far the keyboard is up in scene 2.
func keyboardUp(t float64) float64 {
	return math.Min(outCubic(prog(t, T.fieldTap, T.fieldTap+0.35)), 1-inOutCubic(prog(t, T.sendTap+0.5, T.sendTap+0.85)))
}

// chatScreen is scene 2's phone: a chat that asks for the error.
func (v *vid) chatScreen() {
	th := v.th
	ui.Column().Style(abs(12, 92), s.Width(screenW-24), s.Gap(8)).Children(func() {
		ui.Text("Today · 9:43").Style(s.AlignSelf(s.Center), s.FontSize(10.5), s.TextColor(th.faint), s.MarginBottom(4))
		ui.Box().Style(s.MaxWidth(184), s.Padding(10, 12), s.Radius(6, 18, 18, 18), s.Background(th.bubble)).Children(func() {
			ui.Text(askText).Style(s.FontSize(13), s.LineHeight(1.42), s.TextColor(th.text))
		})
		v.during(T.sendTap, T.end, func() {
			ui.Box().Style(s.AlignSelf(s.End), s.MaxWidth(184), s.Padding(10, 12), s.Radius(18, 6, 18, 18), s.Background(th.fill),
				v.dyn(func(t float64) s.Attr {
					in := outCubic(prog(t, T.sendTap, T.sendTap+0.3))
					return s.Of(s.Opacity(f32(in)), s.Pose(s.Transform{Y: f32(12 * (1 - in)), Scale: f32(0.96 + 0.04*in), OriginX: s.Frac(1), OriginY: s.Frac(1)}))
				})).Children(func() {
				ui.Text(errorLine).Style(s.FontSize(11), s.Font("Menlo"), s.LineHeight(1.45), s.TextColor(th.onFill))
			})
		})
	})
	v.composer("Message", func(t float64) string {
		if t >= T.chipTap+0.05 && t < T.sendTap+0.05 {
			return errorLine
		}
		return ""
	})
	v.keyboard()
	v.header("E", "#0d9488", "Elena Petrova", "online", th.ok)
}

// keyboard is Gboard, with the clip it suggests pasting.
func (v *vid) keyboard() {
	th := v.th
	ui.Column().Style(abs(0, screenH-kbH), s.Size(screenW, kbH), s.Padding(6, 5, 0, 5), s.Gap(6), s.Background(th.kb),
		v.dyn(func(t float64) s.Attr { return s.Pose(s.Transform{Y: f32(kbH * (1 - keyboardUp(t)))}) })).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Align(s.Center), s.Padding(0, 4)).Children(func() {
			ui.Row().Style(s.MaxWidth(196), s.Height(28), s.Padding(0, 10), s.Gap(6), s.Align(s.Center), s.Radius(14),
				v.dyn(func(t float64) s.Attr {
					in := outCubic(prog(t, T.fieldTap+0.35, T.fieldTap+0.6))
					p := fade(t, T.chipTap-0.05, T.chipTap+0.2, 0.1)
					return s.Of(s.Opacity(f32(in*(1-on(t >= T.chipTap+0.25)))), s.Background(th.kbKey.Mix(th.fill, f32(0.25*p))))
				})).Children(func() {
				ui.Icon(pasteIcon).Style(s.Size(13), s.TextColor(th.muted), s.NoShrink(true))
				ui.Text(errorLine).Style(s.FontSize(10.5), s.Font("Menlo"), s.TextColor(th.text), s.MaxLines(1))
			})
		})
		for _, row := range []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"} {
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Justify(s.Center)).Children(func() {
				for _, r := range row {
					ui.Row().Style(s.Size(17.4, 27), s.Radius(5), s.Background(th.kbKey), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						ui.Text(string(r)).Style(s.FontSize(12), s.TextColor(th.text))
					})
				}
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Size(36, 27), s.Radius(5), s.Background(th.kbKey.Mix(th.kb, 0.5)))
			ui.Box().Style(s.Size(112, 27), s.Radius(5), s.Background(th.kbKey))
			ui.Box().Style(s.Size(36, 27), s.Radius(5), s.Background(th.fill.Alpha(0.85)))
		})
	})
}
