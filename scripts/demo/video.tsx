import {
  Box,
  Column,
  Icon,
  RichText,
  Row,
  Spacer,
  Text,
  defineVideo,
  linearGradient,
  parseSVG,
  type Child,
  type Gradient,
} from "motionscript"

// The landing page's demo video. Scene 1 copies a meeting link in Notes on
// one Mac and opens it in Safari on another. Scene 2 copies an error line
// on Windows and pastes it in a chat on Android. The end goes back to the
// first frame, so that the video loops. The devices are mockups.
//
// render.sh renders every export and encodes it for the page. To work on
// one, run `mos types scripts/demo` once for editor types, then:
//
//   mos preview scripts/demo/video.tsx --export dark
//   mos still scripts/demo/video.tsx --export lightMobile --frame 474 -o /tmp/demo.png

// ─── Script ──────────────────────────────────────────────────────────────────

const FPS = 60
const T = {
  s1: [0, 8.8],
  s2: [8.8, 19.6],
  end: 19.6,
  swap: 0.8, // how long the end takes to go back to scene 1

  sel1Start: 1.3, sel1End: 2.1, copy1: 2.6, fly1: 2.9,
  click1: 4.6, paste1: 5.2, enter1: 6.35, loaded: 6.7,

  selStart: 10.0, selEnd: 10.9, copy2: 11.4, fly2: 11.7,
  fieldTap: 13.4, chipTap: 14.4, sendTap: 15.3,
}
const FLIGHT = 1.1 // how long a clip takes to cross the stage

const LINK = "meet.acme.com/q4-planning"
const ERROR_LINE = "ERROR 502: gateway timeout on prod-api-03 (req_9f41c)"
const ASK = "Can you send the exact error line from staging?"
const TERM_LINES: [string, string, string][] = [
  ["09:41:02", "INFO ", "upstream healthcheck ok (14ms)"],
  ["09:41:06", "WARN ", "retrying connection to prod-api-03"],
  ["09:41:08", "", ERROR_LINE],
  ["09:41:09", "INFO ", "fallback worker ready"],
]

// ─── Math ────────────────────────────────────────────────────────────────────

const clamp01 = (x: number) => Math.min(1, Math.max(0, x))
const lerp = (a: number, b: number, t: number) => a + (b - a) * t
const prog = (t: number, a: number, b: number) => clamp01((t - a) / (b - a))
const outCubic = (t: number) => 1 - Math.pow(1 - t, 3)
const inOutCubic = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2)
// fade is 0 before a, 1 from a+d until b, and 0 again after b+d.
const fade = (t: number, a: number, b: number, d: number) => Math.min(prog(t, a, a + d), 1 - prog(t, b, b + d))
const on = (c: boolean) => (c ? 1 : 0)

// looping reports whether the end is going back to the first scene.
const looping = (t: number) => t >= T.end - T.swap
// t1 is scene 1's time. While the end comes back to the start, it runs
// from below 0 so that scene 1 shows its first frame.
const t1 = (t: number) => (t >= T.s2[0] + 1 ? t - T.end : t)

// ─── Colors ──────────────────────────────────────────────────────────────────

function rgb(hex: string): [number, number, number] {
  const n = parseInt(hex.slice(1), 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}
const alpha = (hex: string, a: number) => {
  const [r, g, b] = rgb(hex)
  return `rgba(${r},${g},${b},${a})`
}
const mix = (a: string, b: string, p: number) => {
  const x = rgb(a), y = rgb(b)
  const c = x.map((v, i) => Math.round(lerp(v, y[i], p)))
  return "#" + c.map((v) => v.toString(16).padStart(2, "0")).join("")
}

type Theme = ReturnType<typeof themeFor>

function themeFor(dark: boolean) {
  if (dark) {
    return {
      dark,
      bg: "#0f1115", text: "#eceef2", muted: "#98a0ae", faint: "#6b7280", line: "#2a2e38",
      win: "#1b1d23", winBar: "#22252c", winEdge: "rgba(255,255,255,0.09)", surface: "#20232a",
      field: "#23262e", fieldEdge: "#3a3f4b",
      accent: "#60a5fa", fill: "#3b82f6", onFill: "#ffffff", ok: "#4ade80",
      keyBg: "#262a33", keyEdge: "#3a3f4b", keyText: "#eceef2",
      screen: "#111318", bubble: "#23272f", kb: "#1e2026", kbKey: "#3a3d45",
      shadow: "rgba(0,0,0,0.55)", chipShadow: { y: 10, blur: 26, color: "rgba(0,0,0,0.5)" },
    }
  }
  return {
    dark,
    bg: "#ffffff", text: "#14171d", muted: "#575f6d", faint: "#8a919e", line: "#e7e9ee",
    win: "#ffffff", winBar: "#f6f6f8", winEdge: "rgba(0,0,0,0.11)", surface: "#f7f8fa",
    field: "#f1f3f6", fieldEdge: "#d9dce3",
    accent: "#2563eb", fill: "#2563eb", onFill: "#ffffff", ok: "#16a34a",
    keyBg: "#ffffff", keyEdge: "#d4d7de", keyText: "#14171d",
    screen: "#ffffff", bubble: "#eef1f5", kb: "#e8eaed", kbKey: "#ffffff",
    shadow: "rgba(15,23,42,0.13)", chipShadow: { y: 10, blur: 26, color: "rgba(15,23,42,0.22)" },
  }
}

// ─── Icons & gradients ───────────────────────────────────────────────────────
// mos wants these built once at the top level, not in render.

const lockIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 -960 960 960"><path fill="currentColor" d="M240-80q-33 0-56.5-23.5T160-160v-400q0-33 23.5-56.5T240-640h40v-80q0-83 58.5-141.5T480-920q83 0 141.5 58.5T680-720v80h40q33 0 56.5 23.5T800-560v400q0 33-23.5 56.5T720-80H240Zm0-80h480v-400H240v400Zm240-120q33 0 56.5-23.5T560-360q0-33-23.5-56.5T480-440q-33 0-56.5 23.5T400-360q0 33 23.5 56.5T480-280ZM360-640h240v-80q0-50-35-85t-85-35q-50 0-85 35t-35 85v80ZM240-160v-400 400Z"/></svg>`)
const pasteIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="5" y="4.5" width="14" height="16.5" rx="2" fill="none" stroke="currentColor" stroke-width="1.8"/><rect x="8.5" y="2.5" width="7" height="4" rx="1.2" fill="currentColor"/></svg>`)
const sendIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 12l16-8-6 16-2.5-6.5z" fill="currentColor"/></svg>`)
const laptopIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="4.5" y="5" width="15" height="10.5" rx="1.5" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M2 18.5h20" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>`)
const windowsIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M3 3h8.5v8.5H3zM12.5 3H21v8.5h-8.5zM3 12.5h8.5V21H3zM12.5 12.5H21V21h-8.5z"/></svg>`)
const phoneIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="6.5" y="2.5" width="11" height="19" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M10.5 18.5h3" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>`)
const backIcon = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M15 5l-7 7 7 7" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
const arrow = parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><path d="M8.2 4.6v17.2l4-3.9 2.6 6.1 3-1.3-2.6-6h5.7z" fill="#000" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>`)

const walls = {
  mac: linearGradient({ from: "#c7d5f6", to: "#ead7ef", angle: 135, oklab: true }),
  macDark: linearGradient({ from: "#1c2747", to: "#3d2b55", angle: 135, oklab: true }),
  win: linearGradient({ from: "#e3ecfb", to: "#8fb6f2", angle: 160, oklab: true }),
  winDark: linearGradient({ from: "#0a1730", to: "#1f4687", angle: 160, oklab: true }),
}
const bases = {
  pc: linearGradient({ from: "#3a3c42", to: "#1f2024", angle: 180 }),
  pcDark: linearGradient({ from: "#4a4d55", to: "#2c2e33", angle: 180 }),
  mac: linearGradient({ from: "#e4e6ea", to: "#b9bcc3", angle: 180 }),
  macDark: linearGradient({ from: "#6b6f78", to: "#40434a", angle: 180 }),
}

// ─── Stage geometry, in DIPs ─────────────────────────────────────────────────
// A clip always travels left to right: from the Air to the Pro, then from
// the PC to the phone. A laptop's x and y are its lid's top left corner.

const STAGE_W = 1200, STAGE_H = 600
const LID_BEZEL = 9, BASE_H = 10, BASE_OVER = 14
const lidW = (sw: number) => sw + 2 * LID_BEZEL
const lidH = (sh: number) => sh + 2 * LID_BEZEL

const PHONE_W = 236, PHONE_H = 500, PHONE_Y = 60, PHONE_X = 1160 - PHONE_W, BEZEL = 8
const SCREEN_W = PHONE_W - 2 * BEZEL, SCREEN_H = PHONE_H - 2 * BEZEL

// The Air stands in front on the left, the Pro behind it on the right.
const MAC_SW = 382, MAC_SH = 239
const AIR_X = 394, AIR_Y = 560 - BASE_H - MAC_SH - 2 * LID_BEZEL
const PRO_X = 1160 - BASE_OVER - MAC_SW - 2 * LID_BEZEL, PRO_Y = 60

const PC_SW = 472, PC_SH = 295, PC_X = 394
const PC_Y = PHONE_Y + PHONE_H - BASE_H - PC_SH - 2 * LID_BEZEL // level with the phone's bottom

const MENU_BAR_H = 16, TASKBAR_H = 22
const APP_X = 10, APP_Y = MENU_BAR_H + 8
const APP_W = MAC_SW - 20, APP_H = MAC_SH - APP_Y - 10
const NOTES_BAR_H = 26, SAFARI_BAR_H = 32

const LINK_X = AIR_X + LID_BEZEL + APP_X + 16
const LINK_Y = AIR_Y + LID_BEZEL + APP_Y + NOTES_BAR_H + 114
const LINK_H = 18
const LINK_W = LINK.length * 6.54 // at 12 DIPs
const FIELD_W = 200
const FIELD_CX = PRO_X + LID_BEZEL + APP_X + APP_W / 2
const FIELD_CY = PRO_Y + LID_BEZEL + APP_Y + SAFARI_BAR_H / 2

const TERM_X = 10, TERM_Y = 10, TERM_W = PC_SW - 20, TERM_H = PC_SH - TASKBAR_H - 20
const TERM_BAR_H = 28, TERM_FONT = 10, TERM_LH = 1.65, TERM_PAD_X = 14
const TERM_TOP = PC_Y + LID_BEZEL + TERM_Y + TERM_BAR_H + 10
const TERM_LEFT = PC_X + LID_BEZEL + TERM_X + TERM_PAD_X
const CHAR_W = TERM_FONT * 0.602 // one Menlo character
const SEL_AX = TERM_LEFT + 9 * CHAR_W, SEL_AY = TERM_TOP + 3.5 * TERM_FONT * TERM_LH
const SEL_BX = SEL_AX + ERROR_LINE.length * CHAR_W

const KB_H = 186
const PHONE_SPOTS = {
  field: [92, SCREEN_H - 34],
  sug: [104, SCREEN_H - KB_H + 22],
  send: [SCREEN_W - 34, SCREEN_H - KB_H - 34],
}
const onPhone = (x: number, y: number): [number, number] => [PHONE_X + BEZEL + x, PHONE_Y + BEZEL + y]

const MOBILE_W = 580, MOBILE_H = 640, CAPTION_H = 170
const VIEW_W = MOBILE_W, VIEW_H = MOBILE_H - CAPTION_H

// ─── Helpers ─────────────────────────────────────────────────────────────────

const abs = (x: number, y: number) => ({ position: "absolute" as const, left: x, top: y })
const full = { position: "absolute" as const, left: 0, top: 0, width: "100%" as const, height: "100%" as const }

// scene1 is how much scene 1 shows at t, and scene2 how much scene 2 shows.
function scene1(t: number) {
  if (looping(t)) return prog(t, T.end - 0.6, T.end)
  return 1 - prog(t, T.s2[0] - 0.45, T.s2[0] - 0.05)
}
const scene2 = (t: number) => prog(t, T.s2[0] - 0.1, T.s2[0] + 0.3) * (1 - prog(t, T.end - T.swap, T.end - 0.4))
const inScene1 = (t: number) => t < T.s2[0] || t >= T.end - 0.6
const inScene2 = (t: number) => t >= T.s2[0] - 0.1 && t < T.end - 0.4

// enter slides a device in from dx as its scene starts, and out the other
// way as it ends.
function enter(scene: 1 | 2, dx: number, t: number) {
  if (scene === 1) {
    const o = scene1(t)
    const x = looping(t) ? dx * (1 - outCubic(o)) : -dx * prog(t, T.s2[0] - 0.45, T.s2[0] - 0.05)
    return { opacity: o, x }
  }
  return { opacity: scene2(t), x: dx * (1 - outCubic(prog(t, T.s2[0] - 0.1, T.s2[0] + 0.3))) }
}

// ─── The video ───────────────────────────────────────────────────────────────

function demo(th: Theme, t: number, frameIndex: number, mobile: boolean): Child {
  function label(x: number, y: number, icon: typeof lockIcon, name: string) {
    return (
      <Row {...abs(x + 2, y - 28)} gap={7} align="center">
        <Icon src={icon} size={15} color={th.faint} />
        <Text fontSize={12.5} fontWeight={600} color={th.muted}>{name}</Text>
      </Row>
    )
  }

  function laptop(x: number, y: number, sw: number, sh: number, mac: boolean, screen: Child) {
    const lw = lidW(sw), lh = lidH(sh)
    let edge = th.dark ? "#44474f" : "#2b2d32"
    let base: Gradient = th.dark ? bases.pcDark : bases.pc
    let baseEdge = "#17181b"
    if (mac) {
      edge = th.dark ? "#5a5e67" : "#c5c8ce"
      base = th.dark ? bases.macDark : bases.mac
      baseEdge = th.dark ? "#34363c" : "#a3a7af"
    }
    const shadow = { y: 14, blur: 36, color: th.shadow }
    return (
      <>
        <Box {...abs(x, y)} width={lw} height={lh} radius={[14, 14, 4, 4]} background="#0b0c0e" borderWidth={1.5} borderColor={edge} shadow={shadow}>
          <Box {...abs(LID_BEZEL - 1.5, LID_BEZEL - 1.5)} width={sw} height={sh} radius={3} overflow="clip">{screen}</Box>
          {mac && <Box {...abs(lw / 2 - 1.5 - 26, LID_BEZEL - 2)} width={52} height={9} radius={[0, 0, 5, 5]} background="#0b0c0e" />}
          <Box {...abs(lw / 2 - 3, 3)} size={3} radius={1.5} background="#24262b" />
        </Box>
        <Box {...abs(x - BASE_OVER, y + lh)} width={lw + 2 * BASE_OVER} height={BASE_H} radius={[1, 1, 9, 9]} background={base}
          borderWidth={[0, 0, 1, 0]} borderColor={baseEdge} shadow={shadow}>
          <Box {...abs(lw / 2 + BASE_OVER - 36, 0)} width={72} height={4} radius={[0, 0, 4, 4]} background={alpha(baseEdge, 0.6)} />
        </Box>
      </>
    )
  }

  function macDesktop(app: string, body: Child) {
    const bar = th.dark ? "rgba(0,0,0,0.35)" : "rgba(255,255,255,0.55)"
    const fg = th.dark ? "#eceef2" : "#1d1f24"
    return (
      <Box {...full} background={th.dark ? walls.macDark : walls.mac}>
        <Row {...abs(0, 0)} width="100%" height={MENU_BAR_H} padding={[0, 10]} gap={11} align="center" background={bar} fontSize={8.5} color={fg}>
          <Text fontSize={10}>{"\uf8ff"}</Text>
          <Text fontWeight="bold">{app}</Text>
          {["File", "Edit", "View"].map((m) => <Text>{m}</Text>)}
          <Spacer />
          <Text>Tue Dec 9  9:41</Text>
        </Row>
        {body}
      </Box>
    )
  }

  function winDesktop(body: Child) {
    const bar = th.dark ? "rgba(28,28,28,0.88)" : "rgba(243,243,243,0.85)"
    const fg = th.dark ? "#ffffff" : "#1a1a1a"
    return (
      <Box {...full} background={th.dark ? walls.winDark : walls.win}>
        {body}
        <Row position="absolute" left={0} bottom={0} width="100%" height={TASKBAR_H} padding={[0, 10]} align="center"
          background={bar} borderWidth={[1, 0, 0, 0]} borderColor={alpha(fg, 0.08)}>
          <Spacer />
          <Row gap={8} align="center">
            <Icon src={windowsIcon} size={12} color="#0078d4" />
            <Row width={70} height={14} radius={7} padding={[0, 6]} align="center" background={alpha(fg, 0.07)}>
              <Text fontSize={7} color={alpha(fg, 0.6)}>Search</Text>
            </Row>
            <Column align="center" gap={2} paddingTop={2}>
              <Row width={14} height={12} radius={2.5} background="#2c2c2c" justify="center" align="center">
                <Text fontSize={5.5} font="Menlo" fontWeight="bold" color="#ffffff">{">_"}</Text>
              </Row>
              <Box width={6} height={2} radius={1} background="#0078d4" />
            </Column>
          </Row>
          <Row grow={1} basis={0} justify="end">
            <Text fontSize={7.5} color={fg}>9:41</Text>
          </Row>
        </Row>
      </Box>
    )
  }

  function macWindow(x: number, y: number, w: number, h: number, barH: number, bar: Child, body: Child) {
    return (
      <Column {...abs(x, y)} width={w} height={h} radius={8} background={th.win} borderWidth={0.75} borderColor={th.winEdge}
        shadow={{ y: 6, blur: 18, color: "rgba(0,0,0,0.18)" }} overflow="clip">
        <Row width="100%" height={barH} padding={[0, 10]} gap={5} align="center" background={th.winBar} borderWidth={[0, 0, 1, 0]} borderColor={th.line}>
          {["#ff5f57", "#febc2e", "#28c840"].map((c) => <Box size={8} radius={4} background={c} />)}
          {bar}
        </Row>
        <Box width="100%" grow={1}>{body}</Box>
      </Column>
    )
  }

  // Scene 1: the Air.
  function notes() {
    const tt = t1(t)
    const n = tt < T.sel1Start || tt >= T.copy1 + 0.3 ? 0 : Math.round(prog(tt, T.sel1Start, T.sel1End) * LINK.length)
    return macWindow(APP_X, APP_Y, APP_W, APP_H, NOTES_BAR_H, null, (
      <>
        <Text {...abs(0, 7)} width={APP_W} textAlign="center" fontSize={9} color={th.faint}>December 9, 2026 at 9:41</Text>
        <Text {...abs(16, 22)} fontSize={16} fontWeight="bold" letterSpacing={-0.2} color={th.text}>Q4 planning</Text>
        <Column {...abs(16, 50)} gap={2}>
          {["•  Kickoff on Thursday at 10:00", "•  Agenda is in the shared doc", "•  Join from the call link:"].map((l) => (
            <Text fontSize={12} lineHeight={1.4} color={th.text}>{l}</Text>
          ))}
        </Column>
        <Row {...abs(16, 114)} height={LINK_H} align="center">
          <RichText fontSize={12} color={th.accent} underline>
            {n > 0 && <Text textBackground={alpha(th.accent, 0.28)}>{LINK.slice(0, n)}</Text>}
            {n < LINK.length && <Text>{LINK.slice(n)}</Text>}
          </RichText>
        </Row>
      </>
    ))
  }

  // Scene 1: the Pro.
  function addressField() {
    const tt = t1(t)
    const focused = tt >= T.click1 && tt < T.enter1
    const state = tt >= T.enter1 ? 3 : tt >= T.paste1 + 0.05 ? 2 : tt >= T.click1 ? 1 : 0
    const caret = on((((tt - T.click1) % 1) + 1) % 1 < 0.55)
    return (
      <Row width={FIELD_W} height={22} radius={6} padding={[0, 8]} gap={4} align="center" background={th.field}
        borderWidth={focused ? 1.5 : 0} borderColor={alpha(th.accent, 0.6)} justify={focused ? "start" : "center"}>
        {state === 0 && <Text fontSize={9.5} color={th.faint}>Search or enter website name</Text>}
        {state === 3 && <Icon src={lockIcon} size={9} color={th.faint} />}
        {state === 3 && <Text fontSize={10} color={th.text}>meet.acme.com</Text>}
        {state === 2 && <Text fontSize={10} color={th.text}>{LINK}</Text>}
        {(state === 1 || state === 2) && <Box width={1} height={12} background={th.accent} opacity={caret} />}
      </Row>
    )
  }

  function startPage() {
    return (
      <Column {...abs(0, 0)} width={APP_W} height={APP_H - SAFARI_BAR_H} padding={[26, 32]} gap={12}>
        <Text fontSize={12.5} fontWeight="bold" color={th.text}>Favorites</Text>
        <Row gap={16}>
          {["#e8eefc", "#fde8e8", "#e6f6ec", "#fdf3e1"].map((c) => (
            <Column gap={5} align="center">
              <Box size={44} radius={10} background={th.dark ? th.surface : c} borderWidth={1} borderColor={th.line} />
              <Box width={30} height={5} radius={2.5} background={th.line} />
            </Column>
          ))}
        </Row>
      </Column>
    )
  }

  function meeting() {
    const inn = outCubic(prog(t1(t), T.loaded, T.loaded + 0.3))
    return (
      <Column {...abs(0, 0)} width={APP_W} height={APP_H - SAFARI_BAR_H} justify="center" align="center" gap={3} opacity={inn} y={6 * (1 - inn)}>
        <Row width={150} height={72} radius={9} background={th.dark ? "#2b3242" : "#1f2430"} justify="center" align="center" marginBottom={6}>
          <Row size={34} radius={17} background="#6366f1" justify="center" align="center">
            <Text fontSize={12} fontWeight="bold" color="#ffffff">JM</Text>
          </Row>
        </Row>
        <Text fontSize={14.5} fontWeight="bold" color={th.text}>Q4 planning</Text>
        <Text fontSize={10} color={th.muted}>Thursday, 10:00 · 6 people</Text>
        <Row width={112} height={26} radius={7} marginTop={6} justify="center" align="center" background={th.fill}>
          <Text fontSize={11} fontWeight={600} color={th.onFill}>Join now</Text>
        </Row>
      </Column>
    )
  }

  function safari() {
    const tt = t1(t)
    const p = outCubic(prog(tt, T.enter1, T.loaded))
    return macWindow(APP_X, APP_Y, APP_W, APP_H, SAFARI_BAR_H, (
      // The lights take 39 DIPs on the left, so the field centers in the window.
      <Row grow={1} justify="center" marginRight={39}>{addressField()}</Row>
    ), (
      <>
        <Box {...abs(0, 0)} height={2} width={APP_W * p} background={th.fill} opacity={1 - prog(tt, T.loaded, T.loaded + 0.2)} />
        {tt >= T.loaded ? meeting() : startPage()}
      </>
    ))
  }

  // Scene 2: the PC.
  function terminal() {
    const bar = th.dark ? "#202020" : "#eeeeee"
    const tab = th.dark ? "#2c2c2c" : "#f9f9f9"
    const barText = th.dark ? "#ffffff" : "#1a1a1a"
    const termFg = "#cccccc", termDim = "#767676"
    const n = t < T.selStart || t >= T.copy2 + 0.3 ? 0 : Math.round(prog(t, T.selStart, T.selEnd) * ERROR_LINE.length)
    const prompt = (...cmd: Child[]) => (
      <RichText><Text color={termFg}>{"PS C:\\app> "}</Text>{cmd}</RichText>
    )
    const errorRow = (time: string) => {
      const runs: [string, string][] = [["ERROR 502:", "#e74856"], [ERROR_LINE.slice("ERROR 502:".length), termFg]]
      let left = n
      return (
        <RichText>
          <Text color={termDim}>{time + " "}</Text>
          {runs.map(([text, col]) => {
            const k = Math.min(left, text.length)
            left -= k
            return [
              k > 0 && <Text color={col} textBackground="rgba(255,255,255,0.3)">{text.slice(0, k)}</Text>,
              k < text.length && <Text color={col}>{text.slice(k)}</Text>,
            ]
          })}
        </RichText>
      )
    }
    return (
      <Column {...abs(TERM_X, TERM_Y)} width={TERM_W} height={TERM_H} radius={6} background="#0c0c0c" borderWidth={0.75} borderColor={th.winEdge}
        shadow={{ y: 6, blur: 18, color: "rgba(0,0,0,0.25)" }} overflow="clip">
        <Row width="100%" height={TERM_BAR_H} paddingLeft={6} align="end" background={bar}>
          <Row width={140} height={23} padding={[0, 10]} gap={6} align="center" radius={[5, 5, 0, 0]} background={tab}>
            <Text fontSize={8.5} font="Menlo" fontWeight="bold" color={barText}>{">_"}</Text>
            <Text fontSize={9.5} color={barText}>PowerShell</Text>
            <Spacer />
            <Text fontSize={8} color={alpha(barText, 0.6)}>✕</Text>
          </Row>
          <Text fontSize={12} color={alpha(barText, 0.7)} padding={[0, 10]} alignSelf="center">+</Text>
          <Spacer />
          <Row alignSelf="stretch" align="center">
            {["─", "☐", "✕"].map((g) => <Text width={34} textAlign="center" fontSize={9} color={alpha(barText, 0.8)}>{g}</Text>)}
          </Row>
        </Row>
        <Column width="100%" padding={[10, TERM_PAD_X]} font="Menlo" fontSize={TERM_FONT} lineHeight={TERM_LH}>
          {prompt(<Text color="#f9f1a5">kubectl</Text>, <Text color={termFg}> logs deploy/api </Text>, <Text color={termDim}>--tail=4</Text>)}
          {TERM_LINES.map((l, i) => {
            if (i === 2) return errorRow(l[0])
            const level = l[1].startsWith("WARN") ? "#c19c00" : "#3b78ff"
            return (
              <RichText>
                <Text color={termDim}>{l[0] + " "}</Text>
                <Text color={level}>{l[1]}</Text>
                <Text color={termFg}>{l[2]}</Text>
              </RichText>
            )
          })}
          {prompt(<Text textBackground={alpha(termFg, on(t % 1 < 0.55))}>{"\u2007"}</Text>)}
        </Column>
      </Column>
    )
  }

  // Scene 2: the phone.
  const keyboardUp = Math.min(outCubic(prog(t, T.fieldTap, T.fieldTap + 0.35)), 1 - inOutCubic(prog(t, T.sendTap + 0.5, T.sendTap + 0.85)))

  function statusBar() {
    return (
      <>
        <Row {...abs(0, 0)} width={SCREEN_W} height={30} padding={[0, 20]} align="center" color={th.text}>
          <Text fontSize={11.5} fontWeight={600}>9:41</Text>
          <Spacer />
          <Text fontSize={10.5} fontWeight="medium">5G  92%</Text>
        </Row>
        <Box {...abs(SCREEN_W / 2 - 5, 10)} size={10} radius={5} background="#000000" />
      </>
    )
  }

  function composer() {
    const text = t >= T.chipTap + 0.05 && t < T.sendTap + 0.05 ? ERROR_LINE : ""
    return (
      <Row position="absolute" left={10} bottom={14} width={SCREEN_W - 20} gap={8} align="end" y={-KB_H * keyboardUp}>
        <Row grow={1} minHeight={40} padding={[9, 14]} align="center" radius={20} background={th.field}>
          {text === ""
            ? <Text fontSize={12.5} color={th.faint}>Message</Text>
            : <Text fontSize={11} font="Menlo" lineHeight={1.4} color={th.text}>{text}</Text>}
        </Row>
        <Row size={40} radius={20} justify="center" align="center" shrink={0}
          background={text !== "" ? th.fill : th.field} color={text !== "" ? th.onFill : th.faint}>
          <Icon src={sendIcon} size={17} />
        </Row>
      </Row>
    )
  }

  function keyboard() {
    const inn = outCubic(prog(t, T.fieldTap + 0.35, T.fieldTap + 0.6))
    const p = fade(t, T.chipTap - 0.05, T.chipTap + 0.2, 0.1)
    return (
      <Column {...abs(0, SCREEN_H - KB_H)} width={SCREEN_W} height={KB_H} padding={[6, 5, 0, 5]} gap={6} background={th.kb} y={KB_H * (1 - keyboardUp)}>
        <Row width="100%" height={32} align="center" padding={[0, 4]}>
          <Row maxWidth={196} height={28} padding={[0, 10]} gap={6} align="center" radius={14}
            opacity={inn * (1 - on(t >= T.chipTap + 0.25))} background={mix(th.kbKey, th.fill, 0.25 * p)}>
            <Icon src={pasteIcon} size={13} color={th.muted} shrink={0} />
            <Text fontSize={10.5} font="Menlo" color={th.text} maxLines={1}>{ERROR_LINE}</Text>
          </Row>
        </Row>
        {["qwertyuiop", "asdfghjkl", "zxcvbnm"].map((row) => (
          <Row width="100%" gap={4} justify="center">
            {[...row].map((r) => (
              <Row width={17.4} height={27} radius={5} background={th.kbKey} justify="center" align="center">
                <Text fontSize={12} color={th.text}>{r}</Text>
              </Row>
            ))}
          </Row>
        ))}
        <Row width="100%" gap={4} justify="center">
          <Box width={36} height={27} radius={5} background={mix(th.kbKey, th.kb, 0.5)} />
          <Box width={112} height={27} radius={5} background={th.kbKey} />
          <Box width={36} height={27} radius={5} background={alpha(th.fill, 0.85)} />
        </Row>
      </Column>
    )
  }

  function chatScreen() {
    const sent = outCubic(prog(t, T.sendTap, T.sendTap + 0.3))
    return (
      <>
        <Column {...abs(12, 92)} width={SCREEN_W - 24} gap={8}>
          <Text alignSelf="center" fontSize={10.5} color={th.faint} marginBottom={4}>Today · 9:43</Text>
          <Box maxWidth={184} padding={[10, 12]} radius={[6, 18, 18, 18]} background={th.bubble}>
            <Text fontSize={13} lineHeight={1.42} color={th.text}>{ASK}</Text>
          </Box>
          {t >= T.sendTap && (
            <Box alignSelf="end" maxWidth={184} padding={[10, 12]} radius={[18, 6, 18, 18]} background={th.fill}
              opacity={sent} y={12 * (1 - sent)} scale={0.96 + 0.04 * sent} origin={[1, 1]}>
              <Text fontSize={11} font="Menlo" lineHeight={1.45} color={th.onFill}>{ERROR_LINE}</Text>
            </Box>
          )}
        </Column>
        {composer()}
        {keyboard()}
        <Row {...abs(0, 30)} width={SCREEN_W} height={50} padding={[0, 10]} gap={8} align="center" borderWidth={[0, 0, 1, 0]} borderColor={th.line}>
          <Icon src={backIcon} size={18} color={th.muted} />
          <Row size={30} radius={15} background="#0d9488" justify="center" align="center">
            <Text fontSize={13} fontWeight="bold" color="#ffffff">E</Text>
          </Row>
          <Column gap={1}>
            <Text fontSize={13.5} fontWeight={650} color={th.text}>Elena Petrova</Text>
            <Text fontSize={10.5} color={th.ok}>online</Text>
          </Column>
        </Row>
      </>
    )
  }

  function phone() {
    return (
      <Box {...full} {...enter(2, 24, t)}>
        {label(PHONE_X, PHONE_Y, phoneIcon, "Pixel 9")}
        <Box {...abs(PHONE_X, PHONE_Y)} width={PHONE_W} height={PHONE_H} radius={40} background={th.dark ? "#2a2d34" : "#1d1f24"} padding={BEZEL}
          shadow={{ y: 18, blur: 50, color: th.shadow }}>
          <Box width="100%" height="100%" radius={32} background={th.screen} overflow="clip">
            {chatScreen()}
            {statusBar()}
          </Box>
        </Box>
      </Box>
    )
  }

  // Clips in flight: sealed on the way, their text turns to noise in the
  // middle and back when they land.
  const NOISE = "7Kq#x9Zf@2mVb&Lp4Rw%Yt8Hn"
  function sealed(text: string, p: number) {
    if (p < 0.2 || p > 0.8) return text
    return [...text].map((c, i) => (c === " " ? c : NOISE[(i * 7 + Math.floor(frameIndex / 4) * 13) % NOISE.length])).join("")
  }
  const hops: { at: number; text: string; from: [number, number]; to: [number, number] }[] = [
    { at: T.fly1, text: LINK, from: [LINK_X + 0.5 * LINK_W, LINK_Y + LINK_H / 2], to: [FIELD_CX, FIELD_CY + 4] },
    { at: T.fly2, text: "ERROR 502: gateway timeout…", from: [TERM_LEFT + 34 * CHAR_W, TERM_TOP + 3.5 * TERM_FONT * TERM_LH], to: onPhone(SCREEN_W / 2, SCREEN_H * 0.42) },
  ]
  function flights() {
    return hops.filter((h) => t >= h.at - 0.05 && t < h.at + FLIGHT + 0.1).map((h) => {
      const p = prog(t, h.at, h.at + FLIGHT)
      const e = inOutCubic(p)
      const [ax, ay] = h.from, [bx, by] = h.to
      // A quadratic curve that rises over the gap.
      const cx = (ax + bx) / 2, cy = Math.min(ay, by) - 110
      const x = (1 - e) * (1 - e) * ax + 2 * (1 - e) * e * cx + e * e * bx
      const y = (1 - e) * (1 - e) * ay + 2 * (1 - e) * e * cy + e * e * by
      const o = Math.min(prog(p, 0, 0.12), 1 - prog(p, 0.88, 1))
      const scale = 0.85 + 0.15 * Math.sin(Math.PI * p)
      // mos has no percent translate, so a wide box centers the chip on x, y.
      return (
        <Row {...abs(x - 300, y - 17)} width={600} height={34} justify="center" opacity={o} scale={scale}>
          <Row height={34} padding={[0, 14, 0, 12]} gap={8} align="center" radius={17} background={th.fill} shadow={th.chipShadow}>
            <Icon src={lockIcon} size={14} color={th.onFill} />
            <Text fontSize={13} font="Menlo" fontWeight="bold" color={th.onFill}>{sealed(h.text, p)}</Text>
          </Row>
        </Row>
      )
    })
  }

  // The pointer: a move takes it to x, y, arriving at `at`. A click
  // presses there, and a drag goes from the move before at an even pace.
  type Move = { at: number; x: number; y: number; click?: boolean; drag?: boolean }
  const airMoves: Move[] = [
    { at: 0.5, x: AIR_X + 290, y: AIR_Y + 215 },
    { at: T.sel1Start, x: LINK_X, y: LINK_Y + LINK_H / 2, click: true },
    { at: T.sel1End, x: LINK_X + LINK_W, y: LINK_Y + LINK_H / 2, drag: true },
    { at: T.copy1 + 0.6, x: LINK_X + LINK_W + 20, y: LINK_Y + 60 },
  ]
  const proMoves: Move[] = [
    { at: T.fly1 + FLIGHT, x: PRO_X + 290, y: PRO_Y + 215 },
    { at: T.click1, x: FIELD_CX - 30, y: FIELD_CY, click: true },
    { at: T.loaded + 0.6, x: FIELD_CX + 80, y: PRO_Y + 205 },
  ]
  const pcMoves: Move[] = [
    { at: T.s2[0] + 0.4, x: PC_X + 340, y: PC_Y + 250 },
    { at: T.selStart, x: SEL_AX, y: SEL_AY, click: true },
    { at: T.selEnd, x: SEL_BX, y: SEL_AY, drag: true },
    { at: T.copy2 + 0.8, x: SEL_BX + 20, y: SEL_AY + 60 },
  ]
  function pointerAt(moves: Move[]) {
    let x = moves[0].x, y = moves[0].y, press = 0
    for (let i = 1; i < moves.length; i++) {
      const m = moves[i], from = moves[i - 1]
      const d = m.drag ? m.at - from.at : Math.min(m.at - from.at, 0.35 + Math.min(0.4, Math.hypot(m.x - from.x, m.y - from.y) / 1400))
      if (t < m.at - d) break
      let p = prog(t, m.at - d, m.at)
      if (!m.drag) p = inOutCubic(p)
      x = lerp(from.x, m.x, p)
      y = lerp(from.y, m.y, p)
      if (m.click && t >= m.at) press = Math.max(press, 1 - prog(t, m.at, m.at + 0.4))
    }
    return { x, y, press }
  }
  function pointer() {
    return [airMoves, proMoves, pcMoves].flatMap((moves) => {
      const a = moves[0].at - 0.3, b = moves[moves.length - 1].at
      if (t < a || t >= b + 0.3) return []
      const { x, y, press } = pointerAt(moves)
      const squeeze = 1 - 0.12 * Math.sin(Math.min(1, (1 - press) * 3) * Math.PI) * on(press > 0)
      return [
        <Box {...abs(x - 13, y - 13)} size={26} radius={13} borderWidth={1.5} borderColor={alpha(th.accent, 0.7 * press)}
          background={alpha(th.accent, 0.14 * press)} scale={0.3 + 0.9 * (1 - press)} />,
        <Icon src={arrow} {...abs(x - (8.2 * 20) / 28, y - (4.6 * 20) / 28)} size={20} opacity={fade(t, a, b, 0.3)}
          scale={squeeze} origin={[0.29, 0.16]} />,
      ]
    })
  }

  // Taps on the phone, as Android's "Show taps" draws them.
  function touches() {
    const ink = th.dark ? "#e6e6eb" : "#787882"
    return [[T.fieldTap, PHONE_SPOTS.field], [T.chipTap, PHONE_SPOTS.sug], [T.sendTap, PHONE_SPOTS.send]].flatMap(([at, spot]) => {
      const k = at as number, [sx, sy] = spot as number[]
      const end = k + 0.5
      if (t < k - 0.05 || t >= end) return []
      const [x, y] = onPhone(sx, sy)
      const inn = outCubic(prog(t, k - 0.05, k + 0.05))
      return [<Box {...abs(x - 17, y - 17)} size={34} radius={17} background={alpha(ink, 0.35)} borderWidth={1.5} borderColor={alpha(ink, 0.55)}
        opacity={Math.min(inn, 1 - prog(t, end - 0.25, end))} scale={0.7 + 0.3 * inn} />]
    })
  }

  function devices() {
    return (
      <>
        {inScene1(t) && (
          <Box {...full} {...enter(1, 24, t)}>
            {label(PRO_X, PRO_Y, laptopIcon, "MacBook Pro")}
            {laptop(PRO_X, PRO_Y, MAC_SW, MAC_SH, true, macDesktop("Safari", safari()))}
          </Box>
        )}
        {inScene1(t) && (
          <Box {...full} {...enter(1, 24, t)}>
            {label(AIR_X, AIR_Y, laptopIcon, "MacBook Air")}
            {laptop(AIR_X, AIR_Y, MAC_SW, MAC_SH, true, macDesktop("Notes", notes()))}
          </Box>
        )}
        {inScene2(t) && (
          <Box {...full} {...enter(2, -24, t)}>
            {label(PC_X, PC_Y, laptopIcon, "Office PC")}
            {laptop(PC_X, PC_Y, PC_SW, PC_SH, false, winDesktop(terminal()))}
          </Box>
        )}
        {inScene2(t) && phone()}
        {flights()}
        {pointer()}
        {touches()}
      </>
    )
  }

  // Captions, with a progress bar per scene.
  const captions = [
    { title1: "Copy on one Mac.", title2: "Paste on another.", body: "Press ⌘C on one computer and ⌘V on the next. Mac or Windows, in any mix.", note: "End-to-end encrypted · Works over any network" },
    { title1: "Copy on PC.", title2: "Paste on phone.", body: "Copy on Windows or Mac, and it's on your Android clipboard. No taps needed.", note: "Mac, Windows, and Android · Free and open source" },
  ]
  const span = (i: number) => (i === 0 ? T.s1 : T.s2)
  function captionMotion(i: number) {
    const sp = span(i)
    let inn = outCubic(prog(t, sp[0] + 0.05, sp[0] + 0.45))
    let out = prog(t, sp[1] - 0.35, sp[1] - 0.05)
    if (i === 0) {
      inn = 1
      if (looping(t)) { inn = outCubic(prog(t, T.end - 0.4, T.end)); out = 0 }
    } else if (looping(t)) {
      out = prog(t, T.end - T.swap, T.end - 0.45)
    }
    return { opacity: Math.min(inn, 1 - out), y: 10 * (1 - inn) - 8 * out }
  }
  function progress(i: number, marginBottom: number) {
    return (
      <Row gap={6} marginBottom={marginBottom}>
        {captions.map((_, j) => {
          const p = j < i ? 1 : j === i && !(i === 0 && looping(t)) ? prog(t, span(i)[0], span(i)[1]) : 0
          return (
            <Box width={30} height={3} radius={2} background={th.line} overflow="clip">
              <Box height="100%" width={30 * p} background={th.accent} />
            </Box>
          )
        })}
      </Row>
    )
  }

  const keyPresses = [
    { at: T.copy1 - 0.15, keys: ["⌘", "C"] },
    { at: T.paste1 - 0.15, keys: ["⌘", "V"] },
    { at: T.enter1 - 0.1, keys: ["return"] },
    { at: T.copy2 - 0.15, keys: ["Ctrl", "C"] },
  ]
  function keys(x: number, y: number) {
    return keyPresses.filter((k) => t >= k.at && t < k.at + 1.1).map((k) => {
      const inn = outCubic(prog(t, k.at, k.at + 0.18))
      const o = Math.min(inn, 1 - prog(t, k.at + 0.85, k.at + 1.1))
      return (
        <Row {...abs(x, y)} gap={8} opacity={o} y={8 * (1 - inn)} scale={0.94 + 0.06 * inn} originX={0}>
          {k.keys.map((key, i) => {
            const at = k.at + 0.1 * i
            const p = Math.exp(-Math.max(0, t - at) * 10) * on(t >= at)
            return (
              <Row minWidth={46} height={46} padding={[0, 12]} justify="center" align="center" radius={10} background={th.keyBg}
                borderWidth={[1, 1, 3, 1]} borderColor={th.keyEdge} shadow={{ y: 6, blur: 18, color: "rgba(0,0,0,0.16)" }} y={2 * p}>
                <Text fontSize={[...key].length > 2 ? 16 : 19} fontWeight="medium" color={th.keyText}>{key}</Text>
              </Row>
            )
          })}
        </Row>
      )
    })
  }

  if (!mobile) {
    return (
      <Box width="100%" height="100%" background={th.bg}>
        {captions.map((c, i) => (
          <Column {...abs(56, 0)} width={276} height={STAGE_H} justify="center" {...captionMotion(i)}>
            {progress(i, 22)}
            <Text fontSize={34} fontWeight={750} letterSpacing={-1} lineHeight={1.08} color={th.text}>{c.title1}</Text>
            <Text fontSize={34} fontWeight={750} letterSpacing={-1} lineHeight={1.08} color={th.text}>{c.title2}</Text>
            <Text marginTop={16} fontSize={15} lineHeight={1.5} color={th.muted}>{c.body}</Text>
            <Box width="100%" height={1} background={th.line} marginTop={20} marginBottom={12} />
            <Text fontSize={12.5} lineHeight={1.45} color={th.faint}>{c.note}</Text>
          </Column>
        ))}
        {devices()}
        {keys(56, 478)}
      </Box>
    )
  }

  // The phone cut puts the caption above and moves a camera over the
  // desktop stage, close on whichever device is in use.
  const fit = (x: number, y: number, w: number, h: number) => {
    const scale = Math.min((VIEW_W - 32) / w, (VIEW_H - 24) / (h + 28))
    return [scale, x + w / 2, y - 14 + h / 2]
  }
  const airShot = fit(AIR_X - BASE_OVER, AIR_Y, lidW(MAC_SW) + 2 * BASE_OVER, lidH(MAC_SH) + BASE_H)
  const proShot = fit(PRO_X - BASE_OVER, PRO_Y, lidW(MAC_SW) + 2 * BASE_OVER, lidH(MAC_SH) + BASE_H)
  const pcShot = fit(PC_X - BASE_OVER, PC_Y, lidW(PC_SW) + 2 * BASE_OVER, lidH(PC_SH) + BASE_H)
  const phoneShot = fit(PHONE_X, PHONE_Y, PHONE_W, PHONE_H)
  const cuts = [
    { at: T.fly1, d: FLIGHT, to: proShot, back: 0.38 },
    { at: T.s2[0] - 0.5, d: 0.8, to: pcShot, back: 0.15 },
    { at: T.fly2, d: FLIGHT, to: phoneShot, back: 0.38 },
    { at: T.end - T.swap, d: T.swap, to: airShot, back: 0.1 },
  ]
  let [scale, cx, cy] = airShot
  for (const c of cuts) {
    if (t < c.at) break
    const p = inOutCubic(prog(t, c.at, c.at + c.d))
    const [s2, x2, y2] = c.to
    scale = lerp(scale, s2, p) * (1 - c.back * Math.sin(Math.PI * p))
    cx = lerp(cx, x2, p)
    cy = lerp(cy, y2, p)
  }
  return (
    <Box width="100%" height="100%" background={th.bg}>
      {captions.map((c, i) => (
        <Column {...abs(28, 0)} width={MOBILE_W - 56} height={CAPTION_H} justify="center" {...captionMotion(i)}>
          {progress(i, 16)}
          <Text fontSize={30} fontWeight={750} letterSpacing={-0.8} lineHeight={1.1} color={th.text}>{c.title1 + " " + c.title2}</Text>
          <Text marginTop={10} fontSize={16} lineHeight={1.45} color={th.muted}>{c.body}</Text>
        </Column>
      ))}
      <Box {...abs(0, CAPTION_H)} width={VIEW_W} height={VIEW_H} overflow="clip">
        <Box {...abs(0, 0)} width={STAGE_W} height={STAGE_H} x={VIEW_W / 2 - cx * scale} y={VIEW_H / 2 - cy * scale} scale={scale} origin={[0, 0]}>
          {devices()}
        </Box>
      </Box>
      {keys(24, MOBILE_H - 24 - 46)}
    </Box>
  )
}

function video(dark: boolean, mobile: boolean) {
  const th = themeFor(dark)
  return defineVideo({
    width: (mobile ? MOBILE_W : STAGE_W) * 2,
    height: (mobile ? MOBILE_H : STAGE_H) * 2,
    scale: 2,
    fps: FPS,
    duration: Math.round(T.end * FPS),
    background: th.bg,
    dark,
    motionBlur: 6,
    render: (frame) => demo(th, frame.exact / FPS, frame.index, mobile),
  })
}

// render.sh names each file after its export: lightMobile is
// demo-light-mobile.mp4.
export const light = video(false, false)
export const dark = video(true, false)
export const lightMobile = video(false, true)
export const darkMobile = video(true, true)
export default light
