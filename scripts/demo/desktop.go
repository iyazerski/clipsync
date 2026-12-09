package main

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The apps on the Macs' screens, in screen DIPs: Notes on the Air and
// Safari on the Pro, each below the menu bar.
const (
	appX, appY = 10.0, menuBarH + 8
	appW, appH = macSW - 20, macSH - appY - 10
	notesBarH  = 26.0
	safariBarH = 32.0
)

// Where the link and Safari's address field are, in stage DIPs.
const (
	linkX  = airX + lidBezel + appX + 16
	linkY  = airY + lidBezel + appY + notesBarH + 114 // the link line's top
	linkH  = 18.0
	fieldW = 200.0

	fieldCX = proX + lidBezel + appX + appW/2
	fieldCY = proY + lidBezel + appY + safariBarH/2
)

// selected1 is how much of the link is selected at scene 1's t.
func selected1(t float64) int {
	if t < T.sel1Start || t >= T.copy1+0.3 {
		return 0
	}
	return int(math.Round(prog(t, T.sel1Start, T.sel1End) * float64(len(link))))
}

// air is scene 1's first Mac: a note with a meeting link.
func (v *vid) air() {
	v.inScene1(func() {
		ui.Box().Style(full, v.enter(1, 24)).Children(func() {
			v.label(airX, airY, laptopIcon, "MacBook Air")
			v.laptop(airX, airY, macSW, macSH, true, func() { v.macDesktop("Notes", v.notes) })
		})
	})
}

func (v *vid) notes() {
	th := v.th
	v.macWindow(appX, appY, appW, appH, notesBarH, func() {}, func() {
		ui.Text("December 9, 2026 at 9:41").Style(abs(0, 7), s.Width(appW), s.TextAlign(s.Center), s.FontSize(9), s.TextColor(th.faint))
		ui.Text("Q4 planning").Style(abs(16, 22), s.FontSize(16), s.FontWeight(s.Bold), s.LetterSpacing(-0.2), s.TextColor(th.text))
		ui.Column().Style(abs(16, 50), s.Gap(2)).Children(func() {
			for _, l := range []string{"•  Kickoff on Thursday at 10:00", "•  Agenda is in the shared doc", "•  Join from the call link:"} {
				ui.Text(l).Style(s.FontSize(12), s.LineHeight(1.4), s.TextColor(th.text))
			}
		})
		ui.Row().Style(abs(16, 114), s.Height(linkH), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() int { return selected1(t1(v.t())) }, func(n int) {
				ui.RichText(func() {
					if n > 0 {
						ui.Text(link[:n]).Style(s.TextBackground(th.accent.Alpha(0.28)))
					}
					if n < len(link) {
						ui.Text(link[n:])
					}
				}).Style(s.FontSize(12), s.TextColor(th.accent), s.Underline(true))
			})
		})
	})
}

// pro is scene 1's second Mac: Safari, where the link opens.
func (v *vid) pro() {
	v.inScene1(func() {
		ui.Box().Style(full, v.enter(1, 24)).Children(func() {
			v.label(proX, proY, laptopIcon, "MacBook Pro")
			v.laptop(proX, proY, macSW, macSH, true, func() { v.macDesktop("Safari", v.safari) })
		})
	})
}

func (v *vid) safari() {
	th := v.th
	v.macWindow(appX, appY, appW, appH, safariBarH, func() {
		// The lights take 39 DIPs on the left, so the field centers in the window.
		ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.MarginRight(39)).Children(v.addressField)
	}, func() {
		// The page loads between ↩ and loaded.
		ui.Box().Style(abs(0, 0), s.Height(2), s.Background(th.fill), v.dyn(func(t float64) s.Attr {
			t = t1(t)
			p := outCubic(prog(t, T.enter1, T.loaded))
			return s.Of(s.Width(f32(appW*p)), s.Opacity(f32(1-prog(t, T.loaded, T.loaded+0.2))))
		}))
		ui.DynamicOn(func() bool { return t1(v.t()) >= T.loaded }, func(ok bool) {
			if ok {
				v.meeting()
				return
			}
			v.startPage()
		})
	})
}

func (v *vid) addressField() {
	th := v.th
	ui.Row().Style(s.Size(fieldW, 22), s.Radius(6), s.Padding(0, 8), s.Gap(4), s.Align(s.Center), s.Background(th.field),
		v.dyn(func(t float64) s.Attr {
			t = t1(t)
			if t >= T.click1 && t < T.enter1 {
				return s.Of(s.BorderWidth(1.5), s.BorderColor(th.accent.Alpha(0.6)), s.Justify(s.Start))
			}
			return s.Of(s.BorderWidth(0), s.Justify(s.Center))
		})).Children(func() {
		ui.DynamicOn(func() int {
			switch t := t1(v.t()); {
			case t >= T.enter1:
				return 3
			case t >= T.paste1+0.05:
				return 2
			case t >= T.click1:
				return 1
			}
			return 0
		}, func(state int) {
			switch state {
			case 0:
				ui.Text("Search or enter website name").Style(s.FontSize(9.5), s.TextColor(th.faint))
			case 3:
				ui.Icon(lockIcon).Style(s.Size(9), s.TextColor(th.faint))
				ui.Text("meet.acme.com").Style(s.FontSize(10), s.TextColor(th.text))
			default:
				if state == 2 {
					ui.Text(link).Style(s.FontSize(10), s.TextColor(th.text))
				}
				ui.Box().Style(s.Size(1, 12), s.Background(th.accent), v.dyn(func(t float64) s.Attr {
					return s.Opacity(f32(on(math.Mod(t1(t)-T.click1, 1) < 0.55)))
				}))
			}
		})
	})
}

// startPage is Safari's new tab: a row of favorites.
func (v *vid) startPage() {
	th := v.th
	ui.Column().Style(abs(0, 0), s.Size(appW, appH-safariBarH), s.Padding(26, 32), s.Gap(12)).Children(func() {
		ui.Text("Favorites").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(th.text))
		ui.Row().Style(s.Gap(16)).Children(func() {
			for _, c := range []string{"#e8eefc", "#fde8e8", "#e6f6ec", "#fdf3e1"} {
				col := s.Hex(c)
				if th.dark {
					col = th.surface
				}
				ui.Column().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Size(44), s.Radius(10), s.Background(col), s.BorderWidth(1), s.BorderColor(th.line))
					ui.Box().Style(s.Size(30, 5), s.Radius(2.5), s.Background(th.line))
				})
			}
		})
	})
}

// meeting is the page the link opens.
func (v *vid) meeting() {
	th := v.th
	preview := s.Hex("#1f2430")
	if th.dark {
		preview = s.Hex("#2b3242")
	}
	ui.Column().Style(abs(0, 0), s.Size(appW, appH-safariBarH), s.Justify(s.Center), s.Align(s.Center), s.Gap(3),
		v.dyn(func(t float64) s.Attr {
			in := outCubic(prog(t1(t), T.loaded, T.loaded+0.3))
			return s.Of(s.Opacity(f32(in)), s.Pose(s.Transform{Y: f32(6 * (1 - in))}))
		})).Children(func() {
		ui.Row().Style(s.Size(150, 72), s.Radius(9), s.Background(preview), s.Justify(s.Center), s.Align(s.Center), s.MarginBottom(6)).Children(func() {
			ui.Row().Style(s.Size(34), s.Radius(17), s.Background(s.Hex("#6366f1")), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Text("JM").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
			})
		})
		ui.Text("Q4 planning").Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(th.text))
		ui.Text("Thursday, 10:00 · 6 people").Style(s.FontSize(10), s.TextColor(th.muted))
		ui.Row().Style(s.Size(112, 26), s.Radius(7), s.MarginTop(6), s.Justify(s.Center), s.Align(s.Center), s.Background(th.fill)).Children(func() {
			ui.Text("Join now").Style(s.FontSize(11), s.FontWeight(s.Weight(600)), s.TextColor(th.onFill))
		})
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

// The terminal on the PC's screen, in screen DIPs, and its first line's
// top in stage DIPs.
const (
	termX, termY     = 10.0, 10.0
	termW, termH     = pcSW - 20, pcSH - taskbarH - 20
	termBarH         = 28.0
	termFont, termLH = 10.0, 1.65
	termPadX         = 14.0
	termTop          = pcY + lidBezel + termY + termBarH + 10
	termLeft         = pcX + lidBezel + termX + termPadX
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
	v.inScene2(func() {
		ui.Box().Style(full, v.enter(2, -24)).Children(func() {
			v.label(pcX, pcY, laptopIcon, "Office PC")
			v.laptop(pcX, pcY, pcSW, pcSH, false, func() { v.winDesktop(v.terminal) })
		})
	})
}

func (v *vid) terminal() {
	th := v.th
	bar := s.Hex("#202020")
	tab := s.Hex("#2c2c2c")
	barText := s.Hex("#ffffff")
	if !th.dark {
		bar, tab, barText = s.Hex("#eeeeee"), s.Hex("#f9f9f9"), s.Hex("#1a1a1a")
	}
	ui.Column().Style(
		abs(termX, termY), s.Size(termW, termH), s.Radius(6), s.Background(termBg), s.BorderWidth(0.75), s.BorderColor(th.winEdge),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.25)}), s.Overflow(s.Clip),
	).Children(func() {
		ui.Row().Style(s.Size(s.Fill, termBarH), s.Padding(0, 0, 0, 6), s.Align(s.End), s.Background(bar)).Children(func() {
			ui.Row().Style(s.Width(140), s.Height(23), s.Padding(0, 10), s.Gap(6), s.Align(s.Center), s.Radius(5, 5, 0, 0), s.Background(tab)).Children(func() {
				ui.Text(">_").Style(s.FontSize(8.5), s.Font("Menlo"), s.FontWeight(s.Bold), s.TextColor(barText))
				ui.Text("PowerShell").Style(s.FontSize(9.5), s.TextColor(barText))
				ui.Spacer()
				ui.Text("✕").Style(s.FontSize(8), s.TextColor(barText.Alpha(0.6)))
			})
			ui.Text("+").Style(s.FontSize(12), s.TextColor(barText.Alpha(0.7)), s.Padding(0, 10), s.AlignSelf(s.Center))
			ui.Spacer()
			ui.Row().Style(s.AlignSelf(s.Stretch), s.Align(s.Center)).Children(func() {
				for _, g := range []string{"─", "☐", "✕"} {
					ui.Text(g).Style(s.Width(34), s.TextAlign(s.Center), s.FontSize(9), s.TextColor(barText.Alpha(0.8)))
				}
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, termPadX), s.Font("Menlo"), s.FontSize(termFont), s.LineHeight(termLH)).Children(func() {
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
