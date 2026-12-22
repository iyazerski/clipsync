package main

import (
	"cmp"
	"embed"
	"log"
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
	iconError    = icon("error")
	iconInfo     = icon("info")
	iconLink     = icon("link")
	iconLock     = icon("lock")
	iconMore     = icon("more_horiz")
	iconPhone    = icon("phone_android")
	iconShow     = icon("visibility")
	iconHide     = icon("visibility_off")
	iconUpdate   = icon("system_update")
	iconMac      = icon("laptop_mac")
	iconDesktop  = icon("desktop_windows")
	iconComputer = func() *ui.SVG {
		if runtime.GOOS == "darwin" {
			return iconMac
		}
		return iconDesktop
	}()
)

var (
	fillBox      = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	mutedText    = s.TextColor(s.Palette.TextMuted)
	singleLine   = s.SingleLine(true)
	singleLineEl = s.Of(s.SingleLine(true), s.Ellipsis("…"))
	cardStyle    = s.Of(
		s.Radius(10),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)
	choiceStyle = s.Of(
		s.Padding(12, 14),
		s.Gap(12),
		s.Radius(10),
		s.Align(s.Center),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	iconBtnStyle = s.Of(
		s.Width(28),
		s.Height(28),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	moreBtnStyle = s.Of(
		s.Width(24),
		s.Height(24),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	sectionTitleStyle = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), mutedText)
	creditTextStyle   = s.Of(s.FontSize(11.5), mutedText)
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
		if vibrant.Get() {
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

	ui.DialogBase(a.adding, func(backdrop, panel ui.Element) {
		bar := c.TitleBar()
		backdrop.Style(
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.RGBA(0, 0, 0, 0.4)),
			s.Dynamic(func() s.Attr {
				// Keep the dialog below the hidden title bar and its window controls.
				top := float32(24)
				if h := float32(bar.Get().Height); h > 0 {
					top = max(h, 48)
				}
				return s.Padding(top, 20, 16, 20)
			}),
		)
		panel.Label(locales.AddTitle()).Style(
			s.Width(s.Fill), s.MaxWidth(420), s.MaxHeight(s.Percent(100)),
			s.Padding(16, 0), s.Gap(8), s.Radius(12),
			s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, 0.25)}),
		)
		ui.Text(locales.AddTitle()).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.Padding(0, 20), s.NoShrink(true))
		ui.ScrollView().Style(s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 20)).Children(a.addDevice)
		})
		ui.Row().Style(s.Justify(s.End), s.Padding(0, 20), s.NoShrink(true)).Children(func() {
			ui.PrimaryButton(locales.Done()).OnClick(func() {
				a.adding.Set(false)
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
	vibrant := ui.Current().Vibrancy()
	ui.Column().Style(fillBox, s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Palette.Background.Alpha(0.35))
		}
		return s.Background(s.Palette.Background)
	})).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MinHeight(s.Percent(100)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Padding(36, 24, 28, 24),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(380), s.Gap(14)).Children(build)
			})
		})
		if footer != nil {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Justify(s.End),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
				s.Dynamic(func() s.Attr {
					if vibrant.Get() {
						return s.Background(s.Transparent)
					}
					return s.Background(s.Palette.Surface)
				}),
			).Children(footer)
		}
	})
	titleBar()
}

func heading(title, intro string) {
	ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextAlign(s.Center))
	ui.Text(intro).Style(s.FontSize(13), mutedText, s.TextAlign(s.Center), s.LineHeight(1.35))
}

func (a *app) welcome() {
	onboarding(func() {
		ui.Image(iconApp).Style(s.Width(56), s.Height(56), s.AlignSelf(s.Center), s.Margin(0, 0, 2, 0))
		heading(locales.WelcomeTitle(), locales.WelcomeIntro())
		ui.Column().Style(s.Gap(8), s.Margin(6, 0, 0, 0)).Children(func() {
			choice(iconComputer, locales.WelcomeFirst(), locales.WelcomeFirstDetail(), func() {
				a.toastIf(a.setUpFirst())
			})
			choice(iconLink, locales.WelcomeJoin(), locales.WelcomeJoinDetail(), func() {
				a.page.Set(pageJoin)
			})
		})
		ui.Row().Style(s.Justify(s.Center), s.Gap(6), s.Margin(4, 0, 0, 0)).Children(func() {
			ui.Link(func() string {
				if r := a.cfg.Get().Relay; r != publicRelay {
					return locales.WelcomeRelay(relayHost(r))
				}
				return locales.WelcomeOwnRelay()
			}, "").Style(s.FontSize(12.5)).OnClick(a.openRelay)
		})
	}, nil)
}

// choice is a clean button with a monochrome icon, a title and a detail line.
func choice(svg *ui.SVG, title, detail string, onClick func()) {
	vibrant := ui.Current().Vibrancy()
	ui.ButtonBase().Label(title).Style(choiceStyle, s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Palette.Surface.Alpha(0.72))
		}
		return s.Attr{}
	})).OnClick(onClick).Children(func() {
		ui.Icon(svg).Style(s.FontSize(20), s.TextColor(s.Palette.Text), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
			ui.Text(detail).Style(s.FontSize(12), mutedText)
		})
		pointing(ui.Icon(iconChevron).Style(s.FontSize(18), mutedText))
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
		pointing(ui.Icon(iconBack).Style(s.FontSize(15)))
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
		ui.Text(locales.JoinTitle()).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(locales.JoinIntro()).Style(s.FontSize(13), mutedText, s.LineHeight(1.35))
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
		ui.Row().Style(s.Gap(8), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			ui.Icon(iconCheck).Style(s.FontSize(22), s.TextColor(s.Palette.Success))
			ui.Text(locales.ReadyTitle()).Style(s.FontSize(20), s.FontWeight(s.Bold))
		})
		ui.Text(locales.ReadyIntro()).Style(s.FontSize(13), mutedText, s.TextAlign(s.Center), s.LineHeight(1.35))
		ui.Column().Style(
			s.Margin(2, 0, 0, 0), s.Padding(14), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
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
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		ui.Icon(svg).Style(s.FontSize(15), mutedText, s.Margin(1, 0, 0, 0))
		ui.Text(text).Style(s.FontSize(11.5), mutedText, s.Grow(1), s.Shrink(1), s.LineHeight(1.35))
	})
}

// addDevice shows how to pair a phone or another computer with this one.
func (a *app) addDevice() {
	c := ui.Current()
	ui.Column().Style(s.Gap(10)).Children(func() {
		ui.Segmented(a.addTab, locales.AddPhone(), locales.AddComputer()).FillEqually().Label(locales.AddTitle())
		ui.Show(func() bool { return a.addTab.Get() == 0 }, func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				a.qrCode()
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(8)).Children(func() {
					step(1, locales.PhoneStep1())
					step(2, locales.PhoneStep2())
					step(3, locales.PhoneStep3())
					ui.Text(locales.PhoneNote()).Style(s.FontSize(11.5), mutedText)
				})
			})
			ui.Text(locales.PhoneCode()).Style(s.FontSize(12), mutedText)
			a.codeBox()
		}, func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				step(1, locales.ComputerStep1())
				ui.Row().Style(s.MarginStart(26), s.Gap(8)).Children(func() {
					ui.Button(locales.CopyDownloadLink()).OnClick(func() {
						c.WriteClipboard(downloadPage)
						c.Toast(locales.Copied())
					})
				})
				step(2, locales.ComputerStep2())
				step(3, locales.ComputerStep3())
				ui.Column().Style(s.MarginStart(26)).Children(a.codeBox)
				ui.Text(locales.OrLink()).Style(s.FontSize(12), mutedText, s.Margin(2, 0, 0, 0), s.MarginStart(26))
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
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinHeight(34)).Children(func() {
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
					ui.Icon(iconError).Style(s.FontSize(16), s.TextColor(color))
					ui.Text(text).Style(s.FontSize(12.5), s.Grow(1), s.Shrink(1))
					ui.Button(locales.CodeNew()).OnClick(a.openInvite)
				case codeRowLoading:
					ui.Spinner().Label(locales.CodeOpening()).Style(s.Width(16), s.Height(16))
					ui.Text(locales.CodeOpening()).Style(s.FontSize(12.5), mutedText)
				default:
					ui.Text(func() string { return client.FormatCode(a.code.Get()) }).
						Direction(ui.LeftToRight).
						Selectable().
						Style(s.Font("ui-monospace"), s.FontSize(22), s.FontWeight(s.Bold), s.Grow(1))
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
				ui.Text(locales.CodeJoined()).Style(s.FontSize(11.5), s.TextColor(s.Palette.Success))
			case 2:
				ui.Text(locales.CodeOnce()).Style(s.FontSize(11.5), mutedText)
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
	ui.Row().Style(s.MarginStart(26), s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			cfg := a.cfg.Get()
			if a.showLink.Get() {
				return cfg.pairLink()
			}
			return cfg.Relay + "/pair#" + strings.Repeat("•", 12)
		}).Direction(ui.LeftToRight).Selectable().Style(
			s.Font("ui-monospace"), s.FontSize(11.5), singleLineEl,
			s.Grow(1), s.Shrink(1), s.Padding(6, 8), s.Radius(7),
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
			}).Style(s.FontSize(15))
		})
		ui.PrimaryButton("").Label(locales.CopyLink()).OnClick(func() {
			a.sys.copySecret(a.cfg.Peek().pairLink())
			c.Toast(locales.Copied())
		}).Children(func() {
			ui.Icon(iconCopy).Style(s.FontSize(14))
			ui.Text(locales.CopyLink()).Style(singleLine)
		})
	})
}

func step(n int, text string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		ui.Box().Style(
			s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true),
			s.Background(s.Palette.SurfaceHover),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Text(strconv.Itoa(n)).Style(s.FontSize(11), s.FontWeight(s.Semibold), mutedText)
		})
		ui.Text(text).Style(s.FontSize(12.5), s.Grow(1), s.Shrink(1), s.LineHeight(1.35))
	})
}

// qrCode draws the pairing link's QR code, black on white whatever the theme,
// as phone cameras read it best.
func (a *app) qrCode() {
	const size = 124
	qrBox := ui.Box().Style(
		s.Width(size+16), s.Height(size+16), s.NoShrink(true),
		s.Padding(8), s.Radius(10), s.Background(s.RGB(255, 255, 255)),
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
		ui.Column().Style(s.Width(370), s.Gap(12)).Children(func() {
			ui.Text(locales.RelayTitle()).Style(s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Text(locales.RelayIntro()).Style(s.FontSize(12.5), mutedText, s.LineHeight(1.35))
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
			ui.Link(locales.RelayGuide(), relayGuide).Style(s.FontSize(12.5))
			ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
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

func tabIndex(p page) int {
	if p == pageSettings {
		return 1
	}
	return 0
}

func (a *app) dashboard() {
	c := ui.Current()
	bar := c.TitleBar()
	vibrant := c.Vibrancy()

	ui.Column().Style(fillBox, s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Palette.Background.Alpha(0.35))
		}
		return s.Background(s.Palette.Background)
	})).Children(func() {
		// Unified toolbar: traffic lights on the left, segmented control centered,
		// and add-device button on the right.
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Height(func() s.Length { return s.Px(max(bar.Get().Height, 48)) }),
			s.Padding(0, 14),
			s.Align(s.Center),
			s.Background(s.Transparent),
		).Children(func() {
			ui.Box().Style(
				s.Grow(1), s.Shrink(1),
				s.MinWidth(func() s.Length { return s.Px(max(bar.Get().Left, 28)) }),
			)

			tab := ui.NewSignal(tabIndex(a.page.Peek()))
			ui.Watch(a.page.Get, func(p, _ page) {
				tab.Set(tabIndex(p))
			})
			ui.Watch(tab.Get, func(i, _ int) {
				if i == 1 {
					a.page.Set(pageSettings)
				} else if a.page.Peek() == pageSettings {
					a.page.Set(pageDevices)
				}
			})
			ui.Segmented(tab, locales.NavDevices(), locales.NavSettings()).Label(locales.NavDevices())

			ui.Row().Style(
				s.Grow(1), s.Shrink(1),
				s.Justify(s.End), s.Align(s.Center),
				s.MinWidth(func() s.Length { return s.Px(max(bar.Get().Right, 28)) }),
			).Children(func() {
				ui.ButtonBase().
					Label(locales.AddDevice()).
					Tooltip(locales.AddDevice()).
					Style(iconBtnStyle).
					OnClick(func() { a.adding.Set(true) }).
					Children(func() {
						ui.Icon(iconAdd).Style(s.FontSize(18), mutedText)
					})
			})
		})

		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.Background(s.Transparent)).Children(func() {
			ui.DynamicOn(a.page.Get, func(p page) {
				ui.ScrollView().Key(p).Style(fillBox).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(8, 16, 20, 16), s.Gap(16),
					).Children(func() {
						if p == pageSettings {
							a.settings()
						} else {
							a.devices()
						}
					})
				})
			})
		})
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

func card() ui.Element {
	vibrant := ui.Current().Vibrancy()
	return ui.Column().Style(cardStyle, s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Palette.Surface.Alpha(0.72))
		}
		return s.Attr{}
	}))
}

func (a *app) devices() {
	c := ui.Current()
	clock := minuteClock()

	ui.Show(func() bool { return a.updates.Get().stage == updateReady }, func() {
		card().Children(func() {
			ui.Row().Style(s.Padding(10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Icon(iconUpdate).Style(s.FontSize(17), s.TextColor(s.Palette.Accent), s.NoShrink(true))
				ui.Text(func() string { return locales.UpdateReady(a.updates.Get().version) }).
					Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1), s.Shrink(1), singleLineEl)
				ui.PrimaryButton(locales.UpdateRestart()).OnClick(a.sys.restart)
			})
		})
	})

	// Compact sync control bar.
	card().Children(func() {
		ui.Row().Style(s.Padding(11, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Box().Style(
				s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true),
				s.Background(func() s.Color { return statusColor(a.sync.Get()) }),
			)
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(2)).Children(func() {
				ui.Text(func() string { return statusLabel(a.sync.Get()) }).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
				ui.Text(func() string { return a.statusDetail(c, clock) }).Style(s.FontSize(12), mutedText, s.LineHeight(1.3))
			})
			ui.Show(func() bool { return a.sync.Get() != syncBroken }, func() {
				on := ui.NewSignal(a.sync.Peek() != syncPaused)
				ui.Watch(func() bool { return a.sync.Get() != syncPaused }, func(v, _ bool) {
					on.Set(v)
				})
				ui.Watch(on.Get, func(v, _ bool) {
					st := a.sync.Peek()
					if v && st == syncPaused {
						a.resume()
					} else if !v && st != syncPaused && st != syncBroken {
						a.pause()
					}
				})
				ui.Switch(on, "").Label(func() string {
					if a.sync.Get() == syncPaused {
						return locales.Resume()
					}
					return locales.Pause()
				})
			})
		})
	})

	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.YourDevices()).Style(sectionTitleStyle, s.MarginStart(4))

		card().Children(func() {
			deviceRow(iconComputer, s.Palette.Text, a.computer, osName(), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text(locales.ThisDevice()).Style(s.FontSize(12), mutedText, singleLine)
					// Aligns the status column with rows that have an overflow button.
					ui.Box().Style(s.Width(24), s.NoShrink(true))
				})
			})
			ui.For(a.others, func(d listedDevice) string { return d.id }, func(d listedDevice) {
				svg, kind := kindLook(d.Kind)
				iconColor := s.Palette.TextMuted
				if d.online {
					iconColor = s.Palette.Text
				}
				ui.Column().Key(d.id).Children(func() {
					ui.Divider().Style(s.MarginStart(42))
					deviceRow(svg, iconColor, d.Name, kind, func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							switch {
							case d.online:
								ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
									ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Success), s.NoShrink(true))
									ui.Text(locales.DeviceOnline()).Style(s.FontSize(12), mutedText, singleLine)
								})
							case d.Pending:
								ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
									ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Warning), s.NoShrink(true))
									ui.Text(locales.DevicePending()).Style(s.FontSize(12), s.TextColor(s.Palette.Warning), singleLine)
								})
							default:
								ui.Text(func() string {
									return locales.DeviceSeen(formatSince(c.Locale(), clock.Get(), d.Seen))
								}).Style(s.FontSize(12), mutedText, singleLine)
							}
							a.deviceMenu(d)
						})
					})
				})
			})
		})
	})

	ui.Show(func() bool { return len(a.others.Get()) == 0 }, func() {
		ui.Text(locales.NoOtherDevices()).Style(s.FontSize(12), mutedText, s.LineHeight(1.35), s.Margin(-6, 4, 0, 4))
	})
}

func deviceRow(svg *ui.SVG, color s.Color, name, detail string, end func()) {
	ui.Row().Style(s.Padding(10, 12, 10, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(svg).Style(s.FontSize(18), s.TextColor(color), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(1)).Children(func() {
			ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(s.Medium), singleLineEl)
			ui.Text(detail).Style(s.FontSize(11.5), mutedText, singleLineEl)
		})
		end()
	})
}

// deviceMenu is what the user can do with another device: remove it, and
// after a new pairing, add it again or take it off this computer's list.
func (a *app) deviceMenu(d listedDevice) {
	ui.ButtonBase().Label(locales.More()).Style(moreBtnStyle).Children(func() {
		ui.Icon(iconMore).Style(s.FontSize(16), mutedText)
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
		return iconDesktop, "Windows"
	case "linux":
		return iconDesktop, "Linux"
	}
	return iconMac, "macOS"
}

func osName() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return "macOS"
}

// settingRow is a row of a settings card: a title with a detail, and its control.
func settingRow[T, D ui.StringValue](title T, detail D, control func()) {
	ui.Row().Style(s.Padding(10, 14), s.Gap(12), s.Align(s.Center), s.MinHeight(42)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13))
			switch d := any(detail).(type) {
			case string:
				if d != "" {
					ui.Text(d).Style(s.FontSize(11.5), mutedText, s.LineHeight(1.3))
				}
			case func() string:
				ui.Text(d).Hidden(func() bool { return d() == "" }).Style(s.FontSize(11.5), mutedText, s.LineHeight(1.3))
			default:
				ui.Text(detail).Style(s.FontSize(11.5), mutedText, s.LineHeight(1.3))
			}
		})
		control()
	})
}

func section(title string, rows func()) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(title).Style(sectionTitleStyle, s.MarginStart(4))
		card().Dividers(s.Rule{Width: 1, Color: s.Palette.Border}).Children(rows)
	})
}

func (a *app) saveSwitch(cfg config, on *ui.Signal[bool]) bool {
	if err := saveConfig(a.path, cfg); err != nil {
		on.Set(!on.Peek())
		a.notify(locales.SaveFailed())
		return false
	}
	a.cfg.Set(cfg)
	return true
}

func (a *app) settings() {
	c := ui.Current()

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
			ui.Select(selected, names).Label(locales.Language()).Style(s.Width(156))
		})
		settingRow(locales.OpenAtLogin(), locales.OpenAtLoginDetail(), func() {
			on := ui.NewSignal(a.sys.openAtLogin())
			ui.Watch(on.Get, func(v, _ bool) {
				if v == a.sys.openAtLogin() {
					return
				}
				if err := a.sys.setOpenAtLogin(v); err != nil {
					log.Printf("setting open at login: %v", err)
					on.Set(a.sys.openAtLogin())
					c.Toast(locales.SaveFailed())
				}
			})
			ui.Switch(on, "").Label(locales.OpenAtLogin())
		})
		tray, trayDetail := locales.ShowInTray(), locales.ShowInTrayDetail()
		if runtime.GOOS == "darwin" {
			tray, trayDetail = locales.ShowInMenuBar(), locales.ShowInMenuBarDetail()
		}
		settingRow(tray, trayDetail, func() {
			on := ui.NewSignal(!a.cfg.Peek().HideTray)
			ui.Watch(on.Get, func(v, _ bool) {
				cfg := a.cfg.Peek()
				if !cfg.HideTray == v {
					return
				}
				cfg.HideTray = !v
				if a.saveSwitch(cfg, on) {
					a.sys.showTray(v)
				}
			})
			ui.Switch(on, "").Label(tray)
		})
	})

	section(locales.SettingsUpdates(), func() {
		ui.Show(func() bool { return a.updates.Get().enabled }, func() {
			settingRow(locales.AutoUpdate(), locales.AutoUpdateDetail(), func() {
				on := ui.NewSignal(!a.cfg.Peek().ManualUpdates)
				ui.Watch(on.Get, func(v, _ bool) {
					cfg := a.cfg.Peek()
					if !cfg.ManualUpdates == v {
						return
					}
					cfg.ManualUpdates = !v
					a.saveSwitch(cfg, on)
				})
				ui.Switch(on, "").Label(locales.AutoUpdate())
			})
		})
		settingRow(func() string { return locales.Version(cmp.Or(appVersion(), "dev")) }, a.updateDetail, func() {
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
					ui.Icon(iconCopy).Style(s.FontSize(14))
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
	ui.Row().Style(s.Justify(s.Center), s.Align(s.Center), s.Gap(6), s.Margin(2, 0, 0, 0)).Children(func() {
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
	if runtime.GOOS == "windows" {
		return locales.UpdatesViaStore()
	}
	return ""
}
