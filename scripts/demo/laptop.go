package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lidW and lidH are the size of a laptop's lid around a sw by sh screen.
func lidW(sw float64) float64 { return sw + 2*lidBezel }
func lidH(sh float64) float64 { return sh + 2*lidBezel }

// laptop draws a laptop whose lid's top left corner is at x, y, with a sw
// by sh screen that screen fills. A Mac has a notch and an aluminum base.
func (v *vid) laptop(x, y, sw, sh float64, mac bool, screen func()) {
	th := v.th
	lw, lh := lidW(sw), lidH(sh)
	edge, base, baseEdge := s.Hex("#2b2d32"), ui.LinearGradient{From: s.Hex("#3a3c42"), To: s.Hex("#1f2024"), Angle: 180}, s.Hex("#17181b")
	if th.dark {
		edge, base = s.Hex("#44474f"), ui.LinearGradient{From: s.Hex("#4a4d55"), To: s.Hex("#2c2e33"), Angle: 180}
	}
	if mac {
		edge, base, baseEdge = s.Hex("#c5c8ce"), ui.LinearGradient{From: s.Hex("#e4e6ea"), To: s.Hex("#b9bcc3"), Angle: 180}, s.Hex("#a3a7af")
		if th.dark {
			edge, base, baseEdge = s.Hex("#5a5e67"), ui.LinearGradient{From: s.Hex("#6b6f78"), To: s.Hex("#40434a"), Angle: 180}, s.Hex("#34363c")
		}
	}
	shadow := s.BoxShadow{Y: 14, Blur: 36, Color: th.winShadow.Color}
	ui.Box().Style(abs(x, y), s.Width(f32(lw)), s.Height(f32(lh)), s.Radius(14, 14, 4, 4), s.Background(s.Hex("#0b0c0e")),
		s.BorderWidth(1.5), s.BorderColor(edge), s.Shadow(shadow)).Children(func() {
		ui.Box().Style(abs(lidBezel-1.5, lidBezel-1.5), s.Width(f32(sw)), s.Height(f32(sh)), s.Radius(3), s.Overflow(s.Clip)).Children(screen)
		if mac {
			// The notch, with its camera.
			ui.Box().Style(abs(lw/2-1.5-26, lidBezel-2), s.Size(52, 9), s.Radius(0, 0, 5, 5), s.Background(s.Hex("#0b0c0e")))
		}
		ui.Box().Style(abs(lw/2-1.5-1.5, 3), s.Size(3), s.Radius(1.5), s.Background(s.Hex("#24262b")))
	})
	ui.Box().Style(abs(x-baseOver, y+lh), s.Width(f32(lw+2*baseOver)), s.Height(baseH), s.Radius(1, 1, 9, 9), ui.GradientFill(base),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(baseEdge), s.Shadow(shadow)).Children(func() {
		// The groove for opening the lid.
		ui.Box().Style(abs(lw/2+baseOver-36, 0), s.Size(72, 4), s.Radius(0, 0, 4, 4), s.Background(baseEdge.Alpha(0.6)))
	})
}

// Wallpapers, made once as a gradient style asks.
var (
	macWall     = ui.LinearGradient{From: s.Hex("#c7d5f6"), To: s.Hex("#ead7ef"), Angle: 135, Oklab: true}
	macWallDark = ui.LinearGradient{From: s.Hex("#1c2747"), To: s.Hex("#3d2b55"), Angle: 135, Oklab: true}
	winWall     = ui.LinearGradient{From: s.Hex("#e3ecfb"), To: s.Hex("#8fb6f2"), Angle: 160, Oklab: true}
	winWallDark = ui.LinearGradient{From: s.Hex("#0a1730"), To: s.Hex("#1f4687"), Angle: 160, Oklab: true}
)

func (v *vid) wallpaper(mac bool) s.Attr {
	switch {
	case mac && v.th.dark:
		return ui.GradientFill(macWallDark)
	case mac:
		return ui.GradientFill(macWall)
	case v.th.dark:
		return ui.GradientFill(winWallDark)
	}
	return ui.GradientFill(winWall)
}

const menuBarH = 16.0

// macDesktop is a Mac's screen: the wallpaper and a menu bar for app.
func (v *vid) macDesktop(app string, body func()) {
	th := v.th
	ui.Box().Style(full, v.wallpaper(true)).Children(func() {
		bar, fg := s.RGBA(255, 255, 255, 0.55), s.Hex("#1d1f24")
		if th.dark {
			bar, fg = s.RGBA(0, 0, 0, 0.35), s.Hex("#eceef2")
		}
		ui.Row().Style(abs(0, 0), s.Size(s.Fill, menuBarH), s.Padding(0, 10), s.Gap(11), s.Align(s.Center), s.Background(bar),
			s.FontSize(8.5), s.TextColor(fg)).Children(func() {
			ui.Text("\uf8ff").Style(s.FontSize(10))
			ui.Text(app).Style(s.FontWeight(s.Bold))
			for _, m := range []string{"File", "Edit", "View"} {
				ui.Text(m)
			}
			ui.Spacer()
			ui.Text("Tue Dec 9  9:41")
		})
		body()
	})
}

const taskbarH = 22.0

// winDesktop is the PC's screen: the wallpaper and the taskbar, with the
// terminal open.
func (v *vid) winDesktop(body func()) {
	th := v.th
	ui.Box().Style(full, v.wallpaper(false)).Children(func() {
		body()
		bar, fg := s.RGBA(243, 243, 243, 0.85), s.Hex("#1a1a1a")
		if th.dark {
			bar, fg = s.RGBA(28, 28, 28, 0.88), s.Hex("#ffffff")
		}
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Size(s.Fill, taskbarH), s.Padding(0, 10), s.Align(s.Center),
			s.Background(bar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(fg.Alpha(0.08))).Children(func() {
			ui.Spacer()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(windowsIcon).Style(s.Size(12), s.TextColor(s.Hex("#0078d4")))
				ui.Row().Style(s.Size(70, 14), s.Radius(7), s.Padding(0, 6), s.Align(s.Center), s.Background(fg.Alpha(0.07))).Children(func() {
					ui.Text("Search").Style(s.FontSize(7), s.TextColor(fg.Alpha(0.6)))
				})
				ui.Column().Style(s.Align(s.Center), s.Gap(2), s.Padding(2, 0, 0, 0)).Children(func() {
					ui.Row().Style(s.Size(14, 12), s.Radius(2.5), s.Background(s.Hex("#2c2c2c")), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						ui.Text(">_").Style(s.FontSize(5.5), s.Font("Menlo"), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
					})
					ui.Box().Style(s.Size(6, 2), s.Radius(1), s.Background(s.Hex("#0078d4")))
				})
			})
			ui.Row().Style(s.Grow(1), s.Basis(0), s.Justify(s.End)).Children(func() {
				ui.Text("9:41").Style(s.FontSize(7.5), s.TextColor(fg))
			})
		})
	})
}

// macWindow is a window on a Mac's screen, at x, y in the screen's DIPs,
// with traffic lights and bar after them in its title bar.
func (v *vid) macWindow(x, y, w, h, barH float64, bar, body func()) {
	th := v.th
	ui.Column().Style(abs(x, y), s.Width(f32(w)), s.Height(f32(h)), s.Radius(8), s.Background(th.win), s.BorderWidth(0.75), s.BorderColor(th.winEdge),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.18)}), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(f32(barH)), s.Padding(0, 10), s.Gap(5), s.Align(s.Center),
			s.Background(th.winBar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.line)).Children(func() {
			for _, c := range []string{"#ff5f57", "#febc2e", "#28c840"} {
				ui.Box().Style(s.Size(8), s.Radius(4), s.Background(s.Hex(c)))
			}
			bar()
		})
		ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(body)
	})
}
