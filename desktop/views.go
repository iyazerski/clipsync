package main

import (
	"embed"
	"math"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/iyazerski/clipsync/desktop/locales"
	"github.com/iyazerski/clipsync/internal/client"
)

const (
	downloadPage = "https://github.com/iyazerski/clipsync/releases/latest"
	relayGuide   = "https://github.com/iyazerski/clipsync#host-your-own-relay"
	authorName   = "Ihar Yazerski"
	authorURL    = "https://buymeacoffee.com/iyazerski"
	repoURL      = "https://github.com/iyazerski/clipsync"
	licenseURL   = "https://github.com/iyazerski/clipsync/blob/main/LICENSE"
	noticesURL   = "https://github.com/iyazerski/clipsync/blob/main/THIRD_PARTY_LICENSES.md"
)

//go:embed icons/*.svg
var iconFiles embed.FS

func icon(name string) *ui.SVG {
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(data)
}

var (
	iconApp      = icon("app")
	iconAdd      = icon("add")
	iconBack     = icon("arrow_back")
	iconCheck    = icon("check_circle")
	iconChevron  = icon("chevron_right")
	iconCopy     = icon("content_copy")
	iconDevices  = icon("devices")
	iconError    = icon("error")
	iconInfo     = icon("info")
	iconLink     = icon("link")
	iconLock     = icon("lock")
	iconMore     = icon("more_horiz")
	iconOffline  = icon("cloud_off")
	iconPause    = icon("pause")
	iconPhone    = icon("phone_android")
	iconResume   = icon("play_arrow")
	iconSettings = icon("settings")
	iconShow     = icon("visibility")
	iconHide     = icon("visibility_off")
	iconSync     = icon("sync")
	iconUpdate   = icon("system_update")
	iconMac      = icon("laptop_mac")
	iconWindows  = icon("desktop_windows")
	iconComputer = func() *ui.SVG {
		if runtime.GOOS == "windows" {
			return iconWindows
		}
		return iconMac
	}()
)

var (
	fillBox      = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	mutedText    = s.TextColor(s.Palette.TextMuted)
	singleLine   = s.SingleLine(true)
	singleLineEl = s.Of(s.SingleLine(true), s.Ellipsis("…"))
	cardStyle    = s.Of(
		s.Radius(12),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)
	choiceStyle = s.Of(
		s.Padding(16),
		s.Gap(14),
		s.Radius(12),
		s.Align(s.Center),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	addMoreStyle = s.Of(
		s.Padding(14, 18),
		s.Gap(14),
		s.Radius(12),
		s.Align(s.Center),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.Border),
		s.BorderStyle(s.Dashed),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	moreBtnStyle = s.Of(
		s.Padding(6),
		s.Radius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	sectionTitleStyle = s.Of(s.FontSize(13), s.FontWeight(s.Semibold), mutedText)
	creditTextStyle   = s.Of(s.FontSize(12), mutedText)
)

type screen int

const (
	screenWelcome screen = iota
	screenJoin
	screenReady
	screenDashboard
)

type inviteKey struct {
	want   bool
	relay  string
	secret string
}

func (a *app) view() {
	c := ui.Current()
	vibrant := c.Vibrancy()

	// Keep a pairing code ready while the app shows how to add a device.
	ui.Watch(func() inviteKey {
		cfg := a.cfg.Get()
		want := cfg.paired() && (a.adding.Get() || a.page.Get() == pageReady)
		if !want {
			return inviteKey{}
		}
		return inviteKey{want: true, relay: cfg.Relay, secret: cfg.Secret}
	}, func(k, _ inviteKey) {
		if k.want {
			a.openInvite()
		} else {
			a.closeInvite()
		}
	})
	ui.OnCleanup(a.closeInvite)

	ui.Watch(a.toast.Get, func(t, _ toastMsg) {
		if t.text != "" {
			a.toast.Set(toastMsg{seq: t.seq})
			c.Toast(t.text)
		}
	})

	c.Root().Style(s.Dynamic(func() s.Attr {
		p := a.page.Get()
		if (p == pageDevices || p == pageSettings) && vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	ui.DynamicOn(func() screen {
		switch a.page.Get() {
		case pageWelcome:
			return screenWelcome
		case pageJoin:
			return screenJoin
		case pageReady:
			return screenReady
		default:
			return screenDashboard
		}
	}, func(sc screen) {
		switch sc {
		case screenWelcome:
			a.welcome()
		case screenJoin:
			a.joinPage()
		case screenReady:
			a.readyPage()
		default:
			a.dashboard()
		}
	})

	a.relayDialog()

	ui.Dialog(a.adding, func(panel ui.Element) {
		panel.Label(locales.AddTitle()).Style(s.MaxWidth(620))
		ui.Column().Style(s.Width(560), s.Gap(18)).Children(func() {
			ui.Row().Children(func() {
				ui.Text(locales.AddTitle()).Style(s.FontSize(20), s.FontWeight(s.Bold), s.Grow(1))
			})
			a.addDevice()
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.PrimaryButton(locales.Done()).OnClick(func() {
					a.adding.Set(false)
				})
			})
		})
	})

	ui.AlertDialog(a.unpairing, locales.UnpairTitle, locales.UnpairText,
		ui.AlertButton{Label: locales.Cancel()},
		ui.AlertButton{Label: locales.Unpair(), Destructive: true, OnClick: func() {
			a.toastIf(a.unpair())
		}},
	)
	ui.AlertDialog(a.askingRemove,
		func() string { return locales.RemoveTitle(a.removing.Get().Name) },
		func() string {
			text := locales.RemoveText(a.removing.Get().Name)
			if a.cfg.Get().Relay != publicRelay {
				text += " " + locales.RemoveTextRelay()
			}
			return text
		},
		ui.AlertButton{Label: locales.Cancel()},
		ui.AlertButton{Label: locales.Remove(), Destructive: true, OnClick: func() {
			a.toastIf(a.removeDevice(a.removing.Peek().id))
		}},
	)
}

// titleBar leaves room for the window controls and lets the empty top of the
// window move it, as a title bar would.
func titleBar() {
	bar := ui.Current().TitleBar()
	ui.Box().DragWindow().
		Hidden(func() bool { return bar.Get().Height <= 0 }).
		Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0),
			s.Height(func() s.Length { return s.Px(bar.Get().Height) }),
		)
}

// onboarding lays out a page of the first launch, centered, with footer's
// buttons, when there's one, always in sight below it.
func onboarding(build, footer func()) {
	ui.Column().Style(fillBox).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MinHeight(s.Percent(100)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Padding(40, 32),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(480), s.Gap(16)).Children(build)
			})
		})
		if footer != nil {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(12, 20), s.Gap(8), s.Justify(s.End),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
			).Children(footer)
		}
	})
	titleBar()
}

func heading(title, intro string) {
	ui.Text(title).Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextAlign(s.Center))
	ui.Text(intro).Style(s.FontSize(14), mutedText, s.TextAlign(s.Center), s.LineHeight(1.35))
}

func (a *app) welcome() {
	onboarding(func() {
		ui.Image(iconApp).Style(s.Width(80), s.Height(80), s.AlignSelf(s.Center), s.Margin(0, 0, 4, 0))
		heading(locales.WelcomeTitle(), locales.WelcomeIntro())
		ui.Column().Style(s.Gap(10), s.Margin(12, 0, 0, 0)).Children(func() {
			choice(iconComputer, locales.WelcomeFirst(), locales.WelcomeFirstDetail(), func() {
				a.toastIf(a.setUpFirst())
			})
			choice(iconLink, locales.WelcomeJoin(), locales.WelcomeJoinDetail(), func() {
				a.page.Set(pageJoin)
			})
		})
		ui.Row().Style(s.Justify(s.Center), s.Gap(6), s.Margin(8, 0, 0, 0)).Children(func() {
			ui.Link(func() string {
				if r := a.cfg.Get().Relay; r != publicRelay {
					return locales.WelcomeRelay(relayHost(r))
				}
				return locales.WelcomeOwnRelay()
			}, "").Style(s.FontSize(13)).OnClick(a.openRelay)
		})
	}, nil)
}

// choice is a large button with an icon, a title and a detail line.
func choice(svg *ui.SVG, title, detail string, onClick func()) {
	ui.ButtonBase().Label(title).Style(choiceStyle).OnClick(onClick).Children(func() {
		badge(svg, s.Palette.Accent)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold))
			ui.Text(detail).Style(s.FontSize(13), mutedText)
		})
		pointing(ui.Icon(iconChevron).Style(s.FontSize(20), mutedText))
	})
}

// badge is an icon on a soft square of its color.
func badge(svg *ui.SVG, color s.Color) {
	ui.Box().Style(
		s.Width(40), s.Height(40), s.Radius(10), s.Background(color.Alpha(0.14)),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Icon(svg).Style(s.FontSize(22), s.TextColor(color))
	})
}

// pointing mirrors an icon that points along the line, right to left.
func pointing(el ui.Element) {
	c := ui.Current()
	el.Style(s.ScaleX(func() float32 {
		if c.Direction() == ui.RightToLeft {
			return -1
		}
		return 1
	}))
}

func backButton(onBack func()) {
	ui.Button("").Label(locales.Back()).OnClick(onBack).Children(func() {
		pointing(ui.Icon(iconBack).Style(s.FontSize(16)))
		ui.Text(locales.Back()).Style(singleLine)
	})
	ui.Shortcut(0, ui.KeyEscape, onBack)
}

func (a *app) joinPage() {
	c := ui.Current()
	submit := func() {
		if a.joining.Peek() || strings.TrimSpace(a.link.Peek()) == "" {
			return
		}
		a.toastIf(a.join())
	}
	onboarding(func() {
		ui.Row().Children(func() {
			backButton(func() {
				a.cancelJoin()
				a.page.Set(pageWelcome)
				a.link.Set("")
				a.joinErr.Set(joinNoError)
			})
		})
		badge(iconLink, s.Palette.Accent)
		ui.Text(locales.JoinTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		ui.Text(locales.JoinIntro()).Style(s.FontSize(14), mutedText, s.LineHeight(1.35))
		ui.Field(locales.JoinLink(), func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.TextInput(a.link).
					Placeholder("42 183 059").
					OnChange(func() { a.joinErr.Set(joinNoError) }).
					OnSubmit(submit).
					Key("link").
					AutoFocus().
					Disabled(a.joining).
					Direction(ui.LeftToRight).
					Style(s.Grow(1), s.Shrink(1))
				ui.Button(locales.Paste()).Disabled(a.joining).OnClick(func() {
					a.link.Set(strings.TrimSpace(c.Clipboard().Text()))
					a.joinErr.Set(joinNoError)
				})
			})
		}).Error(a.joinError)
	}, func() {
		ui.Show(a.joining, func() {
			ui.PrimaryButton("").Label(locales.Joining()).Disabled(true).Children(func() {
				ui.Spinner().Style(s.Width(14), s.Height(14))
				ui.Text(locales.Joining()).Style(singleLine)
			})
		}, func() {
			ui.PrimaryButton(locales.JoinButton()).
				Disabled(func() bool { return strings.TrimSpace(a.link.Get()) == "" }).
				OnClick(submit)
		})
	})
}

func (a *app) joinError() string {
	switch a.joinErr.Get() {
	case joinInvalid:
		return locales.JoinInvalid()
	case joinWrongCode:
		return locales.JoinWrongCode()
	case joinCodeGone:
		return locales.JoinCodeGone()
	case joinOffline:
		return locales.JoinOffline(relayHost(a.cfg.Get().Relay))
	}
	return ""
}

func (a *app) readyPage() {
	onboarding(func() {
		ui.Row().Style(s.Gap(10), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Icon(iconCheck).Style(s.FontSize(30), s.TextColor(s.Palette.Success))
			ui.Text(locales.ReadyTitle()).Style(s.FontSize(26), s.FontWeight(s.Bold))
		})
		ui.Text(locales.ReadyIntro()).Style(s.FontSize(14), mutedText, s.TextAlign(s.Center), s.LineHeight(1.35))
		ui.Column().Style(
			s.Margin(4, 0, 0, 0), s.Padding(20), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).Children(a.addDevice)
		if runtime.GOOS == "darwin" {
			note(iconInfo, locales.PasteboardNote())
		}
	}, func() {
		ui.PrimaryButton(locales.Done()).OnClick(func() {
			a.page.Set(pageDevices)
		})
	})
}

func note(svg *ui.SVG, text string) {
	ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
		ui.Icon(svg).Style(s.FontSize(18), mutedText)
		ui.Text(text).Style(s.FontSize(12.5), mutedText, s.Grow(1), s.Shrink(1), s.LineHeight(1.35))
	})
}

// addDevice shows how to pair a phone or another computer with this one.
func (a *app) addDevice() {
	c := ui.Current()
	ui.Column().Style(s.Gap(18)).Children(func() {
		ui.Segmented(a.addTab, locales.AddPhone(), locales.AddComputer()).FillEqually().Label(locales.AddTitle())
		ui.Show(func() bool { return a.addTab.Get() == 0 }, func() {
			ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
				a.qrCode()
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(14)).Children(func() {
					step(1, locales.PhoneStep1())
					step(2, locales.PhoneStep2())
					step(3, locales.PhoneStep3())
					ui.Text(locales.PhoneNote()).Style(s.FontSize(12), mutedText)
				})
			})
			ui.Text(locales.PhoneCode()).Style(s.FontSize(13), mutedText)
			a.codeBox()
		}, func() {
			ui.Column().Style(s.Gap(14)).Children(func() {
				step(1, locales.ComputerStep1())
				ui.Row().Style(s.MarginStart(34), s.Gap(8)).Children(func() {
					ui.Button(locales.CopyDownloadLink()).OnClick(func() {
						c.WriteClipboard(downloadPage)
						c.Toast(locales.Copied())
					})
				})
				step(2, locales.ComputerStep2())
				step(3, locales.ComputerStep3())
				ui.Column().Style(s.MarginStart(34)).Children(a.codeBox)
				ui.Text(locales.OrLink()).Style(s.FontSize(13), mutedText, s.Margin(6, 0, 0, 0), s.MarginStart(34))
				a.linkBox()
			})
		})
		note(iconLock, locales.SecretWarning())
	})
}

type codeRowKind int

const (
	codeRowLoading codeRowKind = iota
	codeRowReady
	codeRowWrong
	codeRowFailed
)

// codeBox shows the code that another device can join with, and what became
// of the last one.
func (a *app) codeBox() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinHeight(44)).Children(func() {
			ui.DynamicOn(func() codeRowKind {
				switch a.codeNotice.Get() {
				case codeFailed:
					return codeRowFailed
				case codeWrong:
					return codeRowWrong
				}
				if a.code.Get() == "" {
					return codeRowLoading
				}
				return codeRowReady
			}, func(kind codeRowKind) {
				switch kind {
				case codeRowFailed, codeRowWrong:
					text, color := locales.CodeFailed(), s.Palette.Danger
					if kind == codeRowWrong {
						text, color = locales.CodeWrong(), s.Palette.Warning
					}
					ui.Icon(iconError).Style(s.FontSize(18), s.TextColor(color))
					ui.Text(text).Style(s.FontSize(13.5), s.Grow(1), s.Shrink(1))
					ui.Button(locales.CodeNew()).OnClick(a.openInvite)
				case codeRowLoading:
					ui.Spinner().Label(locales.CodeOpening()).Style(s.Width(18), s.Height(18))
					ui.Text(locales.CodeOpening()).Style(s.FontSize(13.5), mutedText)
				default:
					ui.Text(func() string { return client.FormatCode(a.code.Get()) }).
						Direction(ui.LeftToRight).
						Selectable().
						Style(s.Font("ui-monospace"), s.FontSize(30), s.FontWeight(s.Bold), s.Grow(1))
					ui.Button(locales.CodeNew()).OnClick(a.openInvite)
				}
			})
		})
		ui.DynamicOn(func() int {
			if a.codeNotice.Get() == codeJoined {
				return 1
			}
			if a.code.Get() != "" {
				return 2
			}
			return 0
		}, func(caption int) {
			switch caption {
			case 1:
				ui.Text(locales.CodeJoined()).Style(s.FontSize(12.5), s.TextColor(s.Palette.Success))
			case 2:
				ui.Text(locales.CodeOnce()).Style(s.FontSize(12.5), mutedText)
			}
		})
	})
}

func (a *app) linkBox() {
	c := ui.Current()
	toggleLabel := func() string {
		if a.showLink.Get() {
			return locales.HideLink()
		}
		return locales.ShowLink()
	}
	ui.Row().Style(s.MarginStart(34), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			cfg := a.cfg.Get()
			if a.showLink.Get() {
				return cfg.pairLink()
			}
			return cfg.Relay + "/pair#" + strings.Repeat("•", 16)
		}).Direction(ui.LeftToRight).Selectable().Style(
			s.Font("ui-monospace"), s.FontSize(12.5), singleLineEl,
			s.Grow(1), s.Shrink(1), s.Padding(8, 10), s.Radius(8),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		)
		ui.Button("").Label(toggleLabel).Tooltip(toggleLabel).OnClick(func() {
			a.showLink.Set(!a.showLink.Peek())
		}).Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.showLink.Get() {
					return iconHide
				}
				return iconShow
			}).Style(s.FontSize(16))
		})
		ui.PrimaryButton("").Label(locales.CopyLink()).OnClick(func() {
			a.sys.copySecret(a.cfg.Peek().pairLink())
			c.Toast(locales.Copied())
		}).Children(func() {
			ui.Icon(iconCopy).Style(s.FontSize(15))
			ui.Text(locales.CopyLink()).Style(singleLine)
		})
	})
}

func step(n int, text string) {
	ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
		ui.Box().Style(
			s.Width(22), s.Height(22), s.Radius(11), s.NoShrink(true),
			s.Background(s.Palette.Accent.Alpha(0.14)),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Text(strconv.Itoa(n)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		})
		ui.Text(text).Style(s.FontSize(13.5), s.Grow(1), s.Shrink(1), s.LineHeight(1.35), s.Margin(2, 0, 0, 0))
	})
}

// qrCode draws the pairing link's QR code, black on white whatever the theme,
// as phone cameras read it best.
func (a *app) qrCode() {
	const size = 176
	qrBox := ui.Box().Style(
		s.Width(size+24), s.Height(size+24), s.NoShrink(true),
		s.Padding(12), s.Radius(12), s.Background(s.RGB(255, 255, 255)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	).Label(locales.QrLabel()).Draw(func(p *ui.Painter, r ui.Rect) {
		modules := a.qr.Peek()
		n := len(modules)
		if n == 0 {
			return
		}
		// Whole device pixels per module keep the code sharp.
		scale := p.Scale()
		cell := float32(math.Floor(float64(size*scale)/float64(n))) / scale
		x0 := r.X + (r.W-cell*float32(n))/2
		y0 := r.Y + (r.H-cell*float32(n))/2
		black := s.RGB(0, 0, 0)
		for y, row := range modules {
			for x, on := range row {
				if on {
					p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell, H: cell}, black, 0)
				}
			}
		}
	})
	ui.WatchFunc(a.qr.Get, func(_, _ [][]bool) {
		qrBox.Repaint()
	}, nil)
}

func relayHost(relay string) string {
	if u, err := url.Parse(relay); err == nil && u.Host != "" {
		return u.Host
	}
	return relay
}

func (a *app) openRelay() {
	a.relayFailed.Set(false)
	draft := ""
	if r := a.cfg.Peek().Relay; r != publicRelay {
		draft = r
	}
	a.relayDraft.Set(draft)
	a.relayOpen.Set(true)
}

func (a *app) relayDialog() {
	ui.Dialog(a.relayOpen, func(panel ui.Element) {
		panel.Label(locales.RelayTitle())
		save := func() {
			if strings.TrimSpace(a.relayDraft.Peek()) != "" {
				a.toastIf(a.setRelay(a.relayDraft.Peek()))
			}
		}
		ui.Column().Style(s.Width(460), s.Gap(14)).Children(func() {
			ui.Text(locales.RelayTitle()).Style(s.FontSize(20), s.FontWeight(s.Bold))
			ui.Text(locales.RelayIntro()).Style(s.FontSize(13.5), mutedText, s.LineHeight(1.35))
			ui.Field(locales.RelayAddress(), func() {
				ui.TextInput(a.relayDraft).
					Placeholder("https://clip.example.com").
					OnChange(func() { a.relayFailed.Set(false) }).
					OnSubmit(save).
					Key("relay").
					AutoFocus().
					Direction(ui.LeftToRight)
			}).Error(func() string {
				if a.relayFailed.Get() {
					return locales.RelayInvalid()
				}
				return ""
			})
			ui.Show(func() bool { return a.cfg.Get().paired() }, func() {
				note(iconInfo, locales.RelayRepair())
			})
			ui.Link(locales.RelayGuide(), relayGuide).Style(s.FontSize(13))
			ui.Row().Style(s.Gap(8), s.Margin(6, 0, 0, 0)).Children(func() {
				ui.Show(func() bool { return a.cfg.Get().Relay != publicRelay }, func() {
					ui.Button(locales.RelayUsePublic()).OnClick(func() {
						a.toastIf(a.setRelay(publicRelay))
					})
				})
				ui.Spacer()
				ui.Button(locales.Cancel()).OnClick(func() {
					a.relayOpen.Set(false)
				})
				ui.PrimaryButton(locales.Save()).
					Disabled(func() bool { return strings.TrimSpace(a.relayDraft.Get()) == "" }).
					OnClick(save)
			})
		})
	})
}

func (a *app) dashboard() {
	c := ui.Current()
	bar := c.TitleBar()
	vibrant := c.Vibrancy()

	ui.Row().Style(fillBox, s.Align(s.Stretch)).Children(func() {
		ui.Column().DragWindow().Style(
			s.Width(212), s.NoShrink(true), s.Gap(12),
			s.Dynamic(func() s.Attr {
				st := s.Padding(max(bar.Get().Bottom+14, 16), 10, 12, 10)
				if !vibrant.Get() {
					st = s.Of(st, s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
				}
				return st
			}),
		).Children(a.sidebar)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Background(s.Palette.Background)).Children(func() {
			ui.DynamicOn(a.page.Get, func(p page) {
				ui.ScrollView().Key(p).Style(fillBox).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill), s.MaxWidth(720), s.Gap(18),
						s.Padding(func() s.Edges { return s.Pad(max(bar.Get().Height, 20)+12, 32, 32, 32) }),
					).Children(func() {
						if p == pageSettings {
							a.settings()
						} else {
							a.devices()
						}
					})
				})
			})
			titleBar()
		})
	})
}

func sidebarID(p page) string {
	if p == pageSettings {
		return "settings"
	}
	return "devices"
}

func (a *app) sidebar() {
	ui.Row().Style(s.Gap(10), s.Padding(0, 8, 6, 8), s.Align(s.Center)).Children(func() {
		ui.Image(iconApp).Style(s.Width(26), s.Height(26))
		ui.Text("clipsync").Style(s.FontSize(16), s.FontWeight(s.Bold))
	})

	chosen := ui.NewSignal(sidebarID(a.page.Peek()))
	ui.Watch(a.page.Get, func(p, _ page) {
		chosen.Set(sidebarID(p))
	})
	ui.Watch(chosen.Get, func(id, _ string) {
		if id == "settings" {
			a.page.Set(pageSettings)
		} else if a.page.Peek() == pageSettings {
			a.page.Set(pageDevices)
		}
	})

	ui.Sidebar(chosen, func() {
		ui.SidebarItem("devices", iconDevices, locales.NavDevices())
		ui.SidebarItem("settings", iconSettings, locales.NavSettings())
	}).Style(s.Grow(1), s.Background(s.Transparent))

	ui.Show(func() bool { return a.updates.Get().stage == updateReady }, func() {
		ui.PrimaryButton("").Label(locales.UpdateRestart()).OnClick(a.sys.restart).Children(func() {
			ui.Icon(iconUpdate).Style(s.FontSize(16))
			ui.Text(locales.UpdateRestart()).Style(singleLine)
		})
	})

	ui.Row().Style(s.Gap(8), s.Padding(4, 8), s.Align(s.Center)).Children(func() {
		ui.Box().Style(
			s.Width(8), s.Height(8), s.Radius(4),
			s.Background(func() s.Color { return statusColor(a.sync.Get()) }),
		)
		ui.Text(func() string { return statusLabel(a.sync.Get()) }).Style(s.FontSize(12.5), mutedText)
	})
}

func statusColor(st syncState) s.Color {
	switch st {
	case syncConnected:
		return s.Palette.Success
	case syncConnecting, syncOffline:
		return s.Palette.Warning
	case syncRefused, syncBroken:
		return s.Palette.Danger
	}
	return s.Palette.TextMuted
}

func statusLabel(st syncState) string {
	switch st {
	case syncConnecting:
		return locales.StatusConnecting()
	case syncConnected:
		return locales.StatusSyncing()
	case syncOffline:
		return locales.StatusOffline()
	case syncRefused:
		return locales.StatusRefused()
	case syncBroken:
		return locales.StatusBroken()
	}
	return locales.StatusPaused()
}

func (a *app) statusDetail(c *ui.Context, clock *ui.Signal[time.Time]) string {
	host := relayHost(a.cfg.Get().Relay)
	switch a.sync.Get() {
	case syncConnecting:
		return locales.StatusConnectingDetail(host)
	case syncConnected:
		last := a.lastSync.Get()
		if last.IsZero() {
			return locales.StatusSyncingDetail(host)
		}
		return locales.StatusLastSync(host, formatSince(c.Locale(), clock.Get(), last))
	case syncOffline:
		return locales.StatusOfflineDetail(host)
	case syncRefused:
		return locales.StatusRefusedDetail(host)
	case syncBroken:
		return locales.StatusBrokenDetail()
	}
	return locales.StatusPausedDetail()
}

// minuteClock ticks once a minute while the window is visible so relative
// timestamps update without waking a hidden tray window.
func minuteClock() *ui.Signal[time.Time] {
	c := ui.Current()
	now := ui.NewSignal(c.Now())
	hidden := c.WindowHidden()
	ui.Watch(hidden.Get, func(isHidden, _ bool) {
		if isHidden {
			return
		}
		now.Set(c.Now())
		var cancel func()
		var tick func()
		tick = func() {
			now.Set(c.Now())
			cancel = c.After(time.Minute, tick)
		}
		cancel = c.After(time.Minute, tick)
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})
	return now
}

func formatSince(locale string, now, t time.Time) string {
	elapsed := max(now.Sub(t), 0)
	minutes := math.Floor(elapsed.Minutes())
	if minutes < 60 {
		return i18n.FormatRelativeTime(locale, -minutes, i18n.RelativeMinute, i18n.RelativeTimeOptions{Auto: true})
	}
	if hours := math.Floor(elapsed.Hours()); hours < 24 {
		return i18n.FormatRelativeTime(locale, -hours, i18n.RelativeHour, i18n.RelativeTimeOptions{Auto: true})
	}
	return i18n.FormatRelativeTime(locale, -math.Floor(elapsed.Hours()/24), i18n.RelativeDay, i18n.RelativeTimeOptions{Auto: true})
}

func pageHeader(title string, actions func()) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinHeight(32)).Children(func() {
		ui.Text(title).Style(s.FontSize(24), s.FontWeight(s.Bold), s.Grow(1))
		if actions != nil {
			actions()
		}
	})
}

func card() ui.Element {
	return ui.Column().Style(cardStyle)
}

func (a *app) devices() {
	c := ui.Current()
	clock := minuteClock()

	pageHeader(locales.NavDevices(), func() {
		ui.PrimaryButton("").Label(locales.AddDevice()).OnClick(func() {
			a.adding.Set(true)
		}).Children(func() {
			ui.Icon(iconAdd).Style(s.FontSize(16))
			ui.Text(locales.AddDevice()).Style(singleLine)
		})
	})

	card().Children(func() {
		ui.Row().Style(s.Padding(18), s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Box().Style(
				s.Width(40), s.Height(40), s.Radius(10),
				s.Background(func() s.Color { return statusColor(a.sync.Get()).Alpha(0.14) }),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Icon(func() *ui.SVG {
					switch a.sync.Get() {
					case syncPaused:
						return iconPause
					case syncOffline:
						return iconOffline
					case syncRefused, syncBroken:
						return iconError
					default:
						return iconSync
					}
				}).Style(s.FontSize(22), s.TextColor(func() s.Color { return statusColor(a.sync.Get()) }))
			})
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
				ui.Text(func() string { return statusLabel(a.sync.Get()) }).Style(s.FontSize(16), s.FontWeight(s.Semibold))
				ui.Text(func() string { return a.statusDetail(c, clock) }).Style(s.FontSize(13), mutedText, s.LineHeight(1.35))
			})
			ui.DynamicOn(func() int {
				switch a.sync.Get() {
				case syncPaused:
					return 1
				case syncBroken:
					return 0
				default:
					return 2
				}
			}, func(action int) {
				switch action {
				case 1:
					ui.Button("").Label(locales.Resume()).OnClick(a.resume).Children(func() {
						ui.Icon(iconResume).Style(s.FontSize(16))
						ui.Text(locales.Resume()).Style(singleLine)
					})
				case 2:
					ui.Button("").Label(locales.Pause()).OnClick(a.pause).Children(func() {
						ui.Icon(iconPause).Style(s.FontSize(16))
						ui.Text(locales.Pause()).Style(singleLine)
					})
				}
			})
		})
	})

	ui.Text(locales.YourDevices()).Style(sectionTitleStyle, s.Margin(8, 0, -6, 4))

	card().Children(func() {
		deviceRow(iconComputer, s.Palette.Accent, a.computer, osName(), func() {
			ui.Badge(locales.ThisDevice()).Style(s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))
		})
		ui.For(a.others, func(d listedDevice) string { return d.id }, func(d listedDevice) {
			svg, kind := kindLook(d.Kind)
			color := s.Palette.TextMuted
			switch {
			case d.online:
				color = s.Palette.Success
			case d.Pending:
				color = s.Palette.Warning
			}
			ui.Column().Key(d.id).Children(func() {
				ui.Divider().Style(s.MarginStart(68))
				deviceRow(svg, color, d.Name, func() string {
					switch {
					case d.online:
						return kind + " · " + locales.DeviceOnline()
					case d.Pending:
						return kind + " · " + locales.DevicePending()
					default:
						return kind + " · " + locales.DeviceSeen(formatSince(c.Locale(), clock.Get(), d.Seen))
					}
				}, func() { a.deviceMenu(d) })
			})
		})
	})

	ui.Show(func() bool { return len(a.others.Get()) == 0 }, func() {
		ui.Text(locales.NoOtherDevices()).Style(s.FontSize(13), mutedText, s.LineHeight(1.35), s.Margin(-4, 4, 0, 4))
	})

	ui.ButtonBase().Label(locales.AddMore()).Style(addMoreStyle).OnClick(func() {
		a.adding.Set(true)
	}).Children(func() {
		badge(iconAdd, s.Palette.TextMuted)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
			ui.Text(locales.AddMore()).Style(s.FontSize(15), s.FontWeight(s.Semibold))
			ui.Text(locales.AddMoreDetail()).Style(s.FontSize(13), mutedText)
		})
	})
}

func deviceRow[D ui.StringValue](svg *ui.SVG, color s.Color, name string, detail D, end func()) {
	ui.Row().Style(s.Padding(14, 18), s.Gap(14), s.Align(s.Center)).Children(func() {
		badge(svg, color)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(3)).Children(func() {
			ui.Text(name).Style(s.FontSize(15), s.FontWeight(s.Semibold), singleLineEl)
			ui.Text(detail).Style(s.FontSize(13), mutedText, singleLineEl)
		})
		if end != nil {
			end()
		}
	})
}

// deviceMenu is what the user can do with another device: remove it, and
// after a new pairing, add it again or take it off this computer's list.
func (a *app) deviceMenu(d listedDevice) {
	ui.ButtonBase().Label(locales.More()).Style(moreBtnStyle).Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(18), mutedText)
	}).PopoverMenuButton(func(m *ui.Menu) {
		if d.Pending {
			m.Item(locales.AddDevice()).OnClick(func() {
				a.adding.Set(true)
			})
			m.Item(locales.ForgetDevice()).OnClick(func() {
				a.forgetDevice(d.id)
			})
			// It may have joined the new pairing without connecting yet.
			m.Separator()
		}
		m.Item(locales.RemoveDevice()).OnClick(func() {
			a.removing.Set(d)
			a.askingRemove.Set(true)
		})
	})
}

// kindLook is the icon and name of a kind of device.
func kindLook(kind string) (*ui.SVG, string) {
	switch kind {
	case "android":
		return iconPhone, "Android"
	case "windows":
		return iconWindows, "Windows"
	}
	return iconMac, "macOS"
}

func osName() string {
	if runtime.GOOS == "windows" {
		return "Windows"
	}
	return "macOS"
}

// settingRow is a row of a settings card: a title with a detail, and its control.
func settingRow[T, D ui.StringValue](title T, detail D, control func()) {
	ui.Row().Style(s.Padding(12, 16), s.Gap(16), s.Align(s.Center), s.MinHeight(52)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13.5))
			switch d := any(detail).(type) {
			case string:
				if d != "" {
					ui.Text(d).Style(s.FontSize(12), mutedText, s.LineHeight(1.3))
				}
			case func() string:
				ui.Text(d).Hidden(func() bool { return d() == "" }).Style(s.FontSize(12), mutedText, s.LineHeight(1.3))
			default:
				ui.Text(detail).Style(s.FontSize(12), mutedText, s.LineHeight(1.3))
			}
		})
		control()
	})
}

func section(title string, rows func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text(title).Style(sectionTitleStyle, s.Margin(0, 0, 0, 4))
		card().Dividers(s.Rule{Width: 1, Color: s.Palette.Border}).Children(rows)
	})
}

func (a *app) settings() {
	c := ui.Current()
	pageHeader(locales.NavSettings(), nil)

	section(locales.SettingsGeneral(), func() {
		settingRow(locales.Language(), "", func() {
			// "" follows the system's language.
			languages := append([]string{""}, a.sys.languages()...)
			nameFor := func(tag string) string {
				if tag == "" {
					return locales.LanguageSystem()
				}
				return i18n.Autonym(tag)
			}
			names := func() []string {
				_ = c.Locale()
				out := make([]string, len(languages))
				for i, tag := range languages {
					out[i] = nameFor(tag)
				}
				return out
			}
			selected := ui.NewSignal(nameFor(a.sys.language()))
			ui.Watch(func() string {
				_ = c.Locale()
				return nameFor(a.sys.language())
			}, func(name, _ string) {
				selected.Set(name)
			})
			ui.Watch(selected.Get, func(name, prev string) {
				if prev == "" {
					return
				}
				for _, tag := range languages {
					if nameFor(tag) == name {
						if tag != a.sys.language() {
							a.sys.setLanguage(tag)
						}
						return
					}
				}
			})
			ui.Select(selected, names).Label(locales.Language()).Style(s.Width(200))
		})
		settingRow(locales.OpenAtLogin(), locales.OpenAtLoginDetail(), func() {
			on := ui.NewSignal(a.sys.openAtLogin())
			ui.Watch(on.Get, func(v, _ bool) {
				if v == a.sys.openAtLogin() {
					return
				}
				if err := a.sys.setOpenAtLogin(v); err != nil {
					on.Set(a.sys.openAtLogin())
					c.Toast(locales.SaveFailed())
				}
			})
			ui.Switch(on, "").Label(locales.OpenAtLogin())
		})
		tray, trayDetail := locales.ShowInMenuBar(), locales.ShowInMenuBarDetail()
		if runtime.GOOS == "windows" {
			tray, trayDetail = locales.ShowInTray(), locales.ShowInTrayDetail()
		}
		settingRow(tray, trayDetail, func() {
			on := ui.NewSignal(!a.cfg.Peek().HideTray)
			ui.Watch(func() bool { return !a.cfg.Get().HideTray }, func(v, _ bool) {
				on.Set(v)
			})
			ui.Watch(on.Get, func(v, _ bool) {
				cfg := a.cfg.Peek()
				if !cfg.HideTray == v {
					return
				}
				cfg.HideTray = !v
				a.cfg.Set(cfg)
				a.toastIf(a.save())
				a.sys.showTray(v)
			})
			ui.Switch(on, "").Label(tray)
		})
	})

	section(locales.SettingsUpdates(), func() {
		ui.Show(func() bool { return a.updates.Get().enabled }, func() {
			settingRow(locales.AutoUpdate(), locales.AutoUpdateDetail(), func() {
				on := ui.NewSignal(!a.cfg.Peek().ManualUpdates)
				ui.Watch(func() bool { return !a.cfg.Get().ManualUpdates }, func(v, _ bool) {
					on.Set(v)
				})
				ui.Watch(on.Get, func(v, _ bool) {
					cfg := a.cfg.Peek()
					if !cfg.ManualUpdates == v {
						return
					}
					cfg.ManualUpdates = !v
					a.cfg.Set(cfg)
					a.toastIf(a.save())
				})
				ui.Switch(on, "").Label(locales.AutoUpdate())
			})
		})
		settingRow(func() string { return locales.Version(versionText()) }, a.updateDetail, func() {
			ui.DynamicOn(func() updateStage {
				u := a.updates.Get()
				if !u.enabled {
					return -1
				}
				return u.stage
			}, func(stage updateStage) {
				switch stage {
				case -1:
				case updateChecking, updateInstalling:
					ui.Spinner().Label(a.updateDetail)
				case updateAvailable:
					ui.PrimaryButton(locales.UpdateInstall()).OnClick(a.sys.installUpdate)
				case updateReady:
					ui.PrimaryButton(locales.UpdateRestart()).OnClick(a.sys.restart)
				default:
					ui.Button(locales.CheckUpdates()).OnClick(func() { a.sys.checkUpdates(true) })
				}
			})
		})
	})

	section(locales.SettingsRelay(), func() {
		settingRow(
			func() string { return relayHost(a.cfg.Get().Relay) },
			func() string {
				if a.cfg.Get().Relay != publicRelay {
					return locales.RelayOwn()
				}
				return locales.RelayPublic()
			},
			func() {
				ui.Button(locales.RelayChange()).OnClick(a.openRelay)
			},
		)
		ui.Show(func() bool { return a.cfg.Get().Relay != publicRelay }, func() {
			settingRow(locales.RelayToken(), locales.RelayTokenDetail(), func() {
				ui.Button("").Label(locales.Copy()).OnClick(func() {
					token, _ := client.Token(a.cfg.Peek().Secret)
					a.sys.copySecret(token)
					c.Toast(locales.Copied())
				}).Children(func() {
					ui.Icon(iconCopy).Style(s.FontSize(15))
					ui.Text(locales.Copy()).Style(singleLine)
				})
			})
		})
	})

	section(locales.SettingsComputer(), func() {
		settingRow(locales.Logs(), locales.LogsDetail(), func() {
			ui.Button(locales.ShowLogs()).OnClick(a.sys.openLogs)
		})
		settingRow(locales.Unpair(), locales.UnpairDetail(), func() {
			ui.Button(locales.UnpairButton()).Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
				a.unpairing.Set(true)
			})
		})
	})

	credits()
}

func credits() {
	sep := func() { ui.Text("·").Style(creditTextStyle) }
	link := func(label, url string) ui.Element {
		return ui.Link(label, url).Style(creditTextStyle)
	}
	ui.Row().Style(s.Justify(s.Center), s.Align(s.Center), s.Gap(6), s.Margin(4, 0, 0, 0)).Children(func() {
		ui.Text(locales.MadeBy()).Style(creditTextStyle)
		link(authorName, authorURL).Tooltip(locales.BuyCoffee())
		sep()
		link(locales.MitLicense(), licenseURL)
		sep()
		link(locales.Notices(), noticesURL)
		sep()
		link("GitHub", repoURL)
	})
}

func versionText() string {
	if v := appVersion(); v != "" {
		return v
	}
	return "dev"
}

func (a *app) updateDetail() string {
	u := a.updates.Get()
	switch u.stage {
	case updateChecking:
		return locales.UpdateChecking()
	case updateCurrent:
		return locales.UpdateCurrent()
	case updateAvailable:
		return locales.UpdateAvailable(u.version)
	case updateInstalling:
		return locales.UpdateDownloading(u.version)
	case updateReady:
		return locales.UpdateReady(u.version)
	case updateFailed:
		return locales.UpdateFailed()
	}
	return ""
}
