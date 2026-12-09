package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type theme struct {
	dark                          bool
	bg, text, muted, faint, line  s.Color
	win, winBar, winEdge, surface s.Color
	field, fieldEdge              s.Color
	accent, fill, onFill, ok      s.Color
	keyBg, keyEdge, keyText       s.Color
	screen, bubble, shade, tile   s.Color
	kb, kbKey, toast              s.Color
	winShadow, chipShadow         s.BoxShadow
}

func themeFor(dark bool) theme {
	if dark {
		return theme{
			dark: true,
			bg:   s.Hex("#0f1115"), text: s.Hex("#eceef2"), muted: s.Hex("#98a0ae"), faint: s.Hex("#6b7280"), line: s.Hex("#2a2e38"),
			win: s.Hex("#1b1d23"), winBar: s.Hex("#22252c"), winEdge: s.RGBA(255, 255, 255, 0.09), surface: s.Hex("#20232a"),
			field: s.Hex("#23262e"), fieldEdge: s.Hex("#3a3f4b"),
			accent: s.Hex("#60a5fa"), fill: s.Hex("#3b82f6"), onFill: s.Hex("#ffffff"), ok: s.Hex("#4ade80"),
			keyBg: s.Hex("#262a33"), keyEdge: s.Hex("#3a3f4b"), keyText: s.Hex("#eceef2"),
			screen: s.Hex("#111318"), bubble: s.Hex("#23272f"), shade: s.Hex("#1c1f26"), tile: s.Hex("#2a2e37"),
			kb: s.Hex("#1e2026"), kbKey: s.Hex("#3a3d45"), toast: s.Hex("#e3e5ea"),
			winShadow:  s.BoxShadow{Y: 18, Blur: 50, Color: s.RGBA(0, 0, 0, 0.55)},
			chipShadow: s.BoxShadow{Y: 10, Blur: 26, Color: s.RGBA(0, 0, 0, 0.5)},
		}
	}
	return theme{
		bg: s.Hex("#ffffff"), text: s.Hex("#14171d"), muted: s.Hex("#575f6d"), faint: s.Hex("#8a919e"), line: s.Hex("#e7e9ee"),
		win: s.Hex("#ffffff"), winBar: s.Hex("#f6f6f8"), winEdge: s.RGBA(0, 0, 0, 0.11), surface: s.Hex("#f7f8fa"),
		field: s.Hex("#f1f3f6"), fieldEdge: s.Hex("#d9dce3"),
		accent: s.Hex("#2563eb"), fill: s.Hex("#2563eb"), onFill: s.Hex("#ffffff"), ok: s.Hex("#16a34a"),
		keyBg: s.Hex("#ffffff"), keyEdge: s.Hex("#d4d7de"), keyText: s.Hex("#14171d"),
		screen: s.Hex("#ffffff"), bubble: s.Hex("#eef1f5"), shade: s.Hex("#eef1f6"), tile: s.Hex("#ffffff"),
		kb: s.Hex("#e8eaed"), kbKey: s.Hex("#ffffff"), toast: s.Hex("#303236"),
		winShadow:  s.BoxShadow{Y: 18, Blur: 50, Color: s.RGBA(15, 23, 42, 0.13)},
		chipShadow: s.BoxShadow{Y: 10, Blur: 26, Color: s.RGBA(15, 23, 42, 0.22)},
	}
}

// Where the devices stand, in stage DIPs. The phone is on the left in
// scene 1 and on the right in scene 2, so a clip always travels left to
// right.
const (
	phoneW, phoneH, phoneY = 236.0, 500.0, 50.0
	bezel                  = 8.0
	screenW, screenH       = phoneW - 2*bezel, phoneH - 2*bezel
	phoneX1, phoneX2       = 380.0, 1160.0 - phoneW

	macW, macH, macX, macY = 480.0, 360.0, 1160.0 - 480.0, 120.0
	pcW, pcH, pcX, pcY     = 500.0, 236.0, 380.0, 182.0
)

// phoneX is the phone's left edge at t. It crosses the stage between the
// scenes and comes back at the end.
func phoneX(t float64) float64 {
	there := inOutCubic(prog(t, T.s2[0]-0.4, T.s2[0]+0.4))
	back := inOutCubic(prog(t, T.end-T.swap, T.end))
	return lerp(phoneX1, phoneX2, there*(1-back))
}

// t1 is scene 1's time. While the end comes back to the start, it runs
// from below 0 so that scene 1 shows its first frame.
func t1(t float64) float64 {
	if t >= T.s2[0]+1 {
		return t - T.end
	}
	return t
}

func (v *vid) stage() {
	if v.mobile {
		v.stageMobile()
		return
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(v.th.bg)).Children(func() {
		v.captions()
		v.devices()
		v.keys(56, 478)
	})
}

// devices is everything that happens on the stage, in stage DIPs.
func (v *vid) devices() {
	v.mac()
	v.pc()
	v.phone()
	v.flights()
	v.pointer()
	v.touches()
}

type caption struct {
	title1, title2, body, note string
}

var captions = []caption{
	{"Copy on phone.", "Paste on Mac.", "Tap Send clipboard in Quick Settings, then press ⌘V on your Mac.", "End-to-end encrypted · Works over any network"},
	{"Copy on PC.", "Paste on phone.", "Copy on Windows or Mac, and it's on your Android clipboard. No taps needed.", "Mac, Windows, and Android · Free and open source"},
}

func sceneSpan(i int) [2]float64 {
	return [][2]float64{T.s1, T.s2}[i]
}

func (v *vid) captions() {
	th := v.th
	for i, c := range captions {
		ui.Column().Style(abs(56, 0), s.Width(276), s.Height(f32(stageH)), s.Justify(s.Center), v.captionMotion(i)).Children(func() {
			v.progress(i, s.MarginBottom(22))
			ui.Text(c.title1).Style(s.FontSize(34), s.FontWeight(s.Weight(750)), s.LetterSpacing(-1), s.LineHeight(1.08), s.TextColor(th.text))
			ui.Text(c.title2).Style(s.FontSize(34), s.FontWeight(s.Weight(750)), s.LetterSpacing(-1), s.LineHeight(1.08), s.TextColor(th.text))
			ui.Text(c.body).Style(s.MarginTop(16), s.FontSize(15), s.LineHeight(1.5), s.TextColor(th.muted))
			ui.Box().Style(s.Size(s.Fill, 1), s.Background(th.line), s.MarginTop(20), s.MarginBottom(12))
			ui.Text(c.note).Style(s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(th.faint))
		})
	}
}

// looping reports whether the end is going back to the first scene.
func looping(t float64) bool { return t >= T.end-T.swap }

// captionMotion fades caption i in and out with its scene. One caption
// leaves before the next comes in.
func (v *vid) captionMotion(i int) s.Attr {
	span := sceneSpan(i)
	return v.dyn(func(t float64) s.Attr {
		in := outCubic(prog(t, span[0]+0.05, span[0]+0.45))
		out := prog(t, span[1]-0.35, span[1]-0.05)
		if i == 0 {
			in, out = 1, prog(t, span[1]-0.35, span[1]-0.05)
			if looping(t) {
				in, out = outCubic(prog(t, T.end-0.4, T.end)), 0
			}
		} else if looping(t) {
			out = prog(t, T.end-T.swap, T.end-0.45)
		}
		o := math.Min(in, 1-out)
		y := 10*(1-in) - 8*out
		return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Y: f32(y)}))
	})
}

// progress is a bar per scene, filling as caption i's scene plays.
func (v *vid) progress(i int, attrs ...s.Attr) {
	th := v.th
	span := sceneSpan(i)
	ui.Row().Style(append([]s.Attr{s.Gap(6)}, attrs...)...).Children(func() {
		for j := range captions {
			ui.Box().Style(s.Size(30, 3), s.Radius(2), s.Background(th.line), s.Overflow(s.Clip)).Children(func() {
				ui.Box().Style(s.Height(s.Fill), s.Background(th.accent), v.dyn(func(t float64) s.Attr {
					p := 0.0
					if j < i {
						p = 1
					} else if j == i && !(i == 0 && looping(t)) {
						p = prog(t, span[0], span[1])
					}
					return s.Width(f32(30 * p))
				}))
			})
		}
	})
}

// keyPress is a shortcut shown as key caps when it is pressed.
type keyPress struct {
	at   float64
	keys []string
}

var keyPresses = []keyPress{
	{T.paste1 - 0.15, []string{"⌘", "V"}},
	{T.copy2 - 0.15, []string{"Ctrl", "C"}},
}

func (v *vid) keys(x, y float64) {
	th := v.th
	for _, k := range keyPresses {
		v.during(k.at, k.at+1.1, func() {
			ui.Row().Style(abs(x, y), s.Gap(8),
				v.dyn(func(t float64) s.Attr {
					in := outCubic(prog(t, k.at, k.at+0.18))
					o := math.Min(in, 1-prog(t, k.at+0.85, k.at+1.1))
					return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Y: f32(8 * (1 - in)), Scale: f32(0.94 + 0.06*in), OriginX: s.Frac(0)}))
				}),
			).Children(func() {
				for i, key := range k.keys {
					ui.Row().Style(s.MinWidth(46), s.Height(46), s.Padding(0, 12), s.Justify(s.Center), s.Align(s.Center),
						s.Radius(10), s.Background(th.keyBg), s.BorderWidth(1, 1, 3, 1), s.BorderColor(th.keyEdge),
						s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.16)}),
						v.dyn(func(t float64) s.Attr {
							// Each key goes down as it is pressed.
							at := k.at + 0.1*float64(i)
							p := math.Exp(-math.Max(0, t-at)*10) * on(t >= at)
							return s.Pose(s.Transform{Y: f32(2 * p)})
						}),
					).Children(func() {
						size := 19.0
						if len(key) > 2 {
							size = 16
						}
						ui.Text(key).Style(s.FontSize(f32(size)), s.FontWeight(s.Medium), s.TextColor(th.keyText))
					})
				}
			})
		})
	}
}

func icon(src string) *ui.SVG { return ui.MustParseSVG([]byte(src)) }

var (
	// From desktop/icons/lock.svg.
	lockIcon = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 -960 960 960"><path fill="currentColor" d="M240-80q-33 0-56.5-23.5T160-160v-400q0-33 23.5-56.5T240-640h40v-80q0-83 58.5-141.5T480-920q83 0 141.5 58.5T680-720v80h40q33 0 56.5 23.5T800-560v400q0 33-23.5 56.5T720-80H240Zm0-80h480v-400H240v400Zm240-120q33 0 56.5-23.5T560-360q0-33-23.5-56.5T480-440q-33 0-56.5 23.5T400-360q0 33 23.5 56.5T480-280ZM360-640h240v-80q0-50-35-85t-85-35q-50 0-85 35t-35 85v80ZM240-160v-400 400Z"/></svg>`)
	// From android/app/src/main/res/drawable/ic_tile.xml.
	tileIcon = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M9,2h6a1,1 0,0 1,1 1v1h2a2,2 0,0 1,2 2v14a2,2 0,0 1,-2 2h-12a2,2 0,0 1,-2 -2v-14a2,2 0,0 1,2 -2h2v-1a1,1 0,0 1,1 -1zM10,4v1h4v-1zM12,8l-4,4h3v5h2v-5h3z"/></svg>`)
	// The launcher icon, from docs/icon.svg.
	appIcon   = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 108 108"><circle cx="54" cy="54" r="50" fill="#2C2C2E"/><rect x="32" y="30" width="44" height="50" rx="4" fill="#F5F5F7"/><rect x="41" y="25" width="26" height="12" rx="3" fill="#2C2C2E"/><path fill="#2C2C2E" d="M41,50h26v5h-26zM41,62h18v5h-18z"/></svg>`)
	copyIcon  = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><rect x="5.5" y="5.5" width="8" height="8" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.4"/><path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" fill="none" stroke="currentColor" stroke-width="1.4"/></svg>`)
	pasteIcon = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="5" y="4.5" width="14" height="16.5" rx="2" fill="none" stroke="currentColor" stroke-width="1.8"/><rect x="8.5" y="2.5" width="7" height="4" rx="1.2" fill="currentColor"/></svg>`)
	wifiIcon  = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M2.5 9a14 14 0 0 1 19 0M5.5 12.5a9.5 9.5 0 0 1 13 0M8.6 15.9a5 5 0 0 1 6.8 0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/><circle cx="12" cy="19.2" r="1.6" fill="currentColor"/></svg>`)
	btIcon    = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M7 7l10 10-5 4.5v-19l5 4.5L7 17" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
	moonIcon  = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg>`)
	sendIcon  = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 12l16-8-6 16-2.5-6.5z" fill="currentColor"/></svg>`)
	torchIcon = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M7 3h10v4l-3 4v10h-4V11L7 7z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg>`)
	backIcon  = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M15 5l-7 7 7 7" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
	checkIcon = icon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
)
