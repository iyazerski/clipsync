package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Spots on the phone's screen, in screen DIPs from its top left corner.
const (
	fieldX, fieldY = 92.0, screenH - 34.0
	kbH            = 186.0
	sugX, sugY     = 104.0, screenH - kbH + 22.0
	sendX, sendY   = screenW - 34.0, screenH - kbH - 34.0
)

// onPhone is a spot on the screen in stage DIPs.
func onPhone(x, y float64) (float64, float64) {
	return phoneX + bezel + x, phoneY + bezel + y
}

// phone is scene 2's Android phone.
func (v *vid) phone() {
	v.inScene2(func() {
		th := v.th
		frame := s.Hex("#1d1f24")
		if th.dark {
			frame = s.Hex("#2a2d34")
		}
		ui.Box().Style(full, v.enter(2, 24)).Children(func() {
			v.label(phoneX, phoneY, phoneIcon, "Pixel 9")
			ui.Box().Style(abs(phoneX, phoneY), s.Size(phoneW, phoneH), s.Radius(40), s.Background(frame), s.Padding(bezel),
				s.Shadow(th.winShadow)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(32), s.Background(th.screen), s.Overflow(s.Clip)).Children(func() {
					v.chatScreen()
					v.statusBar()
				})
			})
		})
	})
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
