#!/usr/bin/env python3
"""Composes 6.9-inch (1320x2868) opaque App Store screenshots from raw Simulator captures."""

import os
import sys

from PIL import Image, ImageDraw, ImageFilter, ImageFont

W, H = 1320, 2868


def sf(size: int, weight: str = "Bold") -> ImageFont.FreeTypeFont:
    font = ImageFont.truetype("/System/Library/Fonts/SFNS.ttf", size)
    try:
        font.set_variation_by_name(weight)
    except Exception:
        pass
    return font


def paste_sym(canvas: Image.Image, sym_dir: str, name: str, cx: int, cy: int, target_h: int, color=(255, 255, 255, 255)) -> None:
    im = Image.open(os.path.join(sym_dir, f"{name}.png")).convert("RGBA")
    bbox = im.getbbox()
    if bbox:
        im = im.crop(bbox)
    scale = target_h / im.height
    nw = max(1, int(round(im.width * scale)))
    nh = max(1, int(round(im.height * scale)))
    im = im.resize((nw, nh), Image.Resampling.LANCZOS)
    alpha = im.split()[3]
    tinted = Image.new("RGBA", (nw, nh), color)
    tinted.putalpha(alpha.point(lambda a: int(a * (color[3] / 255.0))))
    canvas.alpha_composite(tinted, (int(cx - nw // 2), int(cy - nh // 2)))


def make_bg(glow_xy=(660, 520), glow_rgb=(59, 108, 246), glow_alpha=72, glow_r=780) -> Image.Image:
    grad = Image.new("RGBA", (1, H))
    for y in range(H):
        t = y / (H - 1)
        r = int(11 + 5 * (1 - abs(t - 0.35)))
        g = int(14 + 7 * (1 - abs(t - 0.35)))
        b = int(20 + 16 * (1 - abs(t - 0.35)))
        grad.putpixel((0, y), (r, g, b, 255))
    base = grad.resize((W, H), Image.Resampling.BILINEAR)

    glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)
    gx, gy = glow_xy
    for step in range(40, 0, -1):
        frac = step / 40.0
        rad = int(glow_r * frac)
        alpha = int(glow_alpha * ((1.0 - frac) ** 1.6) * 0.14)
        gd.ellipse((gx - rad, gy - rad, gx + rad, gy + rad), fill=(*glow_rgb, alpha))
    glow = glow.filter(ImageFilter.GaussianBlur(90))
    return Image.alpha_composite(base, glow)


def clean_iphone_name(raw_path: str, bg_rgb: tuple[int, int, int]) -> Image.Image:
    im = Image.open(raw_path).convert("RGBA")
    # Remove simulator model suffix after "iPhone" so screenshots stay model-neutral.
    ImageDraw.Draw(im).rectangle((402, 835, 760, 902), fill=(*bg_rgb, 255))
    return im


def build_control_center_screen(work_dir: str, sym_dir: str) -> Image.Image:
    home = Image.open(os.path.join(work_dir, "raw-homescreen.png")).convert("RGBA")
    bg = home.filter(ImageFilter.GaussianBlur(72))
    cc = Image.alpha_composite(bg, Image.new("RGBA", (W, H), (14, 16, 24, 155)))

    # Keep exact Simulator status bar (9:41, signal, Wi-Fi, 100% battery).
    paired = Image.open(os.path.join(work_dir, "raw-paired.png")).convert("RGBA")
    status_crop = paired.crop((0, 0, W, 145))
    status_mask = status_crop.convert("L").point(lambda p: 0 if p < 28 else min(255, int((p - 28) * 1.15)))
    white_sb = Image.new("RGBA", (W, 145), (255, 255, 255, 255))
    white_sb.putalpha(status_mask)
    cc.alpha_composite(white_sb, (0, 0))

    d = ImageDraw.Draw(cc)

    paste_sym(cc, sym_dir, "plus", 122, 224, 48, (255, 255, 255, 230))
    paste_sym(cc, sym_dir, "power", W - 122, 224, 48, (255, 255, 255, 230))

    # Top Control Center live status pill (.controlWidgetStatus).
    pill_w, pill_h = 540, 86
    pill_x, pill_y = (W - pill_w) // 2, 180
    d.rounded_rectangle(
        (pill_x, pill_y, pill_x + pill_w, pill_y + pill_h),
        radius=43,
        fill=(38, 42, 54, 215),
        outline=(255, 255, 255, 42),
        width=2,
    )
    d.ellipse((pill_x + 28, pill_y + 20, pill_x + 74, pill_y + 66), fill=(48, 209, 88, 255))
    paste_sym(cc, sym_dir, "checkmark", pill_x + 51, pill_y + 43, 24)
    d.text((pill_x + 96, pill_y + 22), "Sync Clipboard", font=sf(34, "Semibold"), fill=(255, 255, 255, 245))
    d.text((pill_x + 368, pill_y + 22), "· Copied", font=sf(34, "Regular"), fill=(84, 232, 124, 255))

    pad_l, gap, cell = 96, 48, 232
    x = [pad_l + i * (cell + gap) for i in range(4)]
    y = [340 + i * (cell + gap) for i in range(6)]
    m2 = cell * 2 + gap
    glass_fill = (30, 34, 46, 178)
    glass_edge = (255, 255, 255, 42)

    def draw_glass_rect(x0, y0_, w, h, r=96):
        d.rounded_rectangle((x0, y0_, x0 + w, y0_ + h), radius=r, fill=glass_fill, outline=glass_edge, width=2)

    def draw_glass_circle(cx, cy, r=cell // 2):
        d.ellipse((cx - r, cy - r, cx + r, cy + r), fill=glass_fill, outline=glass_edge, width=2)

    # Connectivity 2x2 module.
    draw_glass_rect(x[0], y[0], m2, m2, r=104)
    sub_r = 92
    for (cx, cy), fill, sym, sh in [
        ((x[0] + 132, y[0] + 132), (255, 255, 255, 30), "airplane", 68),
        ((x[0] + m2 - 132, y[0] + 132), (52, 120, 246, 255), "airdrop", 64),
        ((x[0] + 132, y[0] + m2 - 132), (52, 120, 246, 255), "wifi", 62),
        ((x[0] + m2 - 132, y[0] + m2 - 132), (48, 209, 88, 255), "antenna", 62),
    ]:
        d.ellipse((cx - sub_r, cy - sub_r, cx + sub_r, cy + sub_r), fill=fill)
        paste_sym(cc, sym_dir, sym, cx, cy, sh)

    # Now Playing 2x2 module.
    draw_glass_rect(x[2], y[0], m2, m2, r=104)
    d.rounded_rectangle((x[2] + 46, y[0] + 46, x[2] + 186, y[0] + 186), radius=30, fill=(255, 255, 255, 34))
    paste_sym(cc, sym_dir, "music", x[2] + 116, y[0] + 116, 62, (255, 255, 255, 190))
    d.text((x[2] + 46, y[0] + 224), "Not Playing", font=sf(38, "Semibold"), fill=(255, 255, 255, 225))
    d.text((x[2] + 46, y[0] + 276), "iPhone", font=sf(32, "Regular"), fill=(255, 255, 255, 130))
    paste_sym(cc, sym_dir, "backward", x[2] + 118, y[0] + 408, 42, (255, 255, 255, 130))
    paste_sym(cc, sym_dir, "play", x[2] + 256, y[0] + 408, 54, (255, 255, 255, 235))
    paste_sym(cc, sym_dir, "forward", x[2] + 394, y[0] + 408, 42, (255, 255, 255, 130))

    # Orientation Lock, Screen Mirroring, and Focus pill.
    draw_glass_circle(x[0] + cell // 2, y[2] + cell // 2)
    paste_sym(cc, sym_dir, "lock_rot", x[0] + cell // 2, y[2] + cell // 2, 76, (255, 255, 255, 235))
    draw_glass_circle(x[1] + cell // 2, y[2] + cell // 2)
    paste_sym(cc, sym_dir, "mirror", x[1] + cell // 2, y[2] + cell // 2, 70, (255, 255, 255, 235))

    draw_glass_rect(x[0], y[3], m2, cell, r=cell // 2)
    d.ellipse((x[0] + 34, y[3] + 34, x[0] + 198, y[3] + 198), fill=(255, 255, 255, 28))
    paste_sym(cc, sym_dir, "moon", x[0] + 116, y[3] + 116, 62, (255, 255, 255, 235))
    d.text((x[0] + 226, y[3] + 92), "Focus", font=sf(44, "Semibold"), fill=(255, 255, 255, 235))

    # Brightness and Volume vertical sliders.
    for col_x, fill_frac, sym_name in [(x[2], 0.68, "sun"), (x[3], 0.54, "speaker")]:
        draw_glass_rect(col_x, y[2], cell, m2, r=104)
        mask = Image.new("L", (cell, m2), 0)
        ImageDraw.Draw(mask).rounded_rectangle((0, 0, cell, m2), radius=104, fill=255)
        fill_layer = Image.new("RGBA", (cell, m2), (0, 0, 0, 0))
        ImageDraw.Draw(fill_layer).rectangle((0, int(m2 * (1.0 - fill_frac)), cell, m2), fill=(242, 244, 248, 245))
        fill_layer.putalpha(Image.composite(fill_layer.split()[3], Image.new("L", (cell, m2), 0), mask))
        cc.alpha_composite(fill_layer, (col_x, y[2]))
        paste_sym(cc, sym_dir, sym_name, col_x + cell // 2, y[2] + m2 - 86, 64, (58, 62, 74, 245))

    # Utility row.
    for idx, (sym, sh) in enumerate([("flashlight", 76), ("timer", 76), ("calc", 68), ("camera", 68)]):
        draw_glass_circle(x[idx] + cell // 2, y[4] + cell // 2)
        paste_sym(cc, sym_dir, sym, x[idx] + cell // 2, y[4] + cell // 2, sh, (255, 255, 255, 235))

    # Hero spotlight row: Sync Clipboard idle tile -> 1 tap -> green checkmark.
    spot_x0 = x[0] - 24
    spot_y0 = y[5] - 34
    spot_w = (x[3] + cell) - x[0] + 48
    spot_h = cell + 140

    sglow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sgd = ImageDraw.Draw(sglow)
    sgd.rounded_rectangle((spot_x0 + 380, spot_y0, spot_x0 + spot_w, spot_y0 + spot_h), radius=120, fill=(48, 209, 88, 72))
    sgd.rounded_rectangle((spot_x0, spot_y0, spot_x0 + 500, spot_y0 + spot_h), radius=120, fill=(59, 108, 246, 60))
    cc = Image.alpha_composite(cc, sglow.filter(ImageFilter.GaussianBlur(45)))
    d = ImageDraw.Draw(cc)

    d.rounded_rectangle(
        (spot_x0, spot_y0, spot_x0 + spot_w, spot_y0 + spot_h),
        radius=104,
        fill=(22, 27, 40, 220),
        outline=(115, 165, 255, 115),
        width=3,
    )

    tile_y = y[5] + cell // 2 + 6
    tile_r = 118
    f_cap = sf(34, "Semibold")

    lx = spot_x0 + 230
    d.ellipse((lx - tile_r, tile_y - tile_r, lx + tile_r, tile_y + tile_r), fill=(48, 56, 74, 245), outline=(255, 255, 255, 75), width=3)
    paste_sym(cc, sym_dir, "clipboard", lx, tile_y, 92, (255, 255, 255, 250))
    b_idle = d.textbbox((0, 0), "Sync Clipboard", font=f_cap)
    d.text((lx - (b_idle[2] - b_idle[0]) // 2, tile_y + tile_r + 22), "Sync Clipboard", font=f_cap, fill=(215, 224, 242, 245))

    mx = spot_x0 + spot_w // 2
    for off, alpha in [(-38, 90), (0, 165), (38, 245)]:
        pts = [(mx + off - 16, tile_y - 30), (mx + off + 16, tile_y), (mx + off - 16, tile_y + 30)]
        d.line(pts, fill=(96, 220, 148, alpha), width=9, joint="curve")
    b_mid = d.textbbox((0, 0), "1 tap", font=sf(30, "Semibold"))
    d.text((mx - (b_mid[2] - b_mid[0]) // 2, tile_y + 52), "1 tap", font=sf(30, "Semibold"), fill=(155, 174, 206, 230))

    rx = spot_x0 + spot_w - 230
    gh = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(gh).ellipse((rx - tile_r - 22, tile_y - tile_r - 22, rx + tile_r + 22, tile_y + tile_r + 22), fill=(48, 209, 88, 115))
    cc = Image.alpha_composite(cc, gh.filter(ImageFilter.GaussianBlur(28)))
    d = ImageDraw.Draw(cc)

    d.ellipse((rx - tile_r, tile_y - tile_r, rx + tile_r, tile_y + tile_r), fill=(48, 209, 88, 255), outline=(145, 255, 175, 160), width=3)
    paste_sym(cc, sym_dir, "checkmark", rx, tile_y, 92)
    b_done = d.textbbox((0, 0), "Copied", font=f_cap)
    d.text((rx - (b_done[2] - b_done[0]) // 2, tile_y + tile_r + 22), "Copied", font=f_cap, fill=(84, 232, 124, 255))

    # Right-edge Control Center page indicator dots and bottom home indicator.
    px_dot = W - 52
    for idx, (sym, active) in enumerate([("heart", True), ("music", False), ("home", False), ("antenna", False)]):
        py_dot = 980 + idx * 82
        if active:
            d.ellipse((px_dot - 26, py_dot - 26, px_dot + 26, py_dot + 26), fill=(255, 255, 255, 50))
        paste_sym(cc, sym_dir, sym, px_dot, py_dot, 30, (255, 255, 255, 240 if active else 110))

    d.rounded_rectangle((W // 2 - 235, H - 54, W // 2 + 235, H - 36), radius=9, fill=(255, 255, 255, 210))
    return cc


def draw_framed_phone(canvas: Image.Image, screen_img: Image.Image, phone_w: int = 1040, top_y: int = 635) -> Image.Image:
    scale = phone_w / screen_img.width
    sw = int(round(screen_img.width * scale))
    sh = int(round(screen_img.height * scale))
    scr = screen_img.resize((sw, sh), Image.Resampling.LANCZOS)

    bezel = 22
    outer_w, outer_h = sw + bezel * 2, sh + bezel * 2
    outer_r, inner_r = 128, 108
    px, py = (W - outer_w) // 2, top_y

    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle(
        (px - 12, py + 24, px + outer_w + 12, py + outer_h + 36),
        radius=outer_r + 8,
        fill=(0, 0, 0, 175),
    )
    canvas = Image.alpha_composite(canvas, shadow.filter(ImageFilter.GaussianBlur(48)))

    halo = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(halo).rounded_rectangle(
        (px - 4, py - 4, px + outer_w + 4, py + outer_h + 4),
        radius=outer_r + 4,
        outline=(91, 141, 239, 55),
        width=6,
    )
    canvas = Image.alpha_composite(canvas, halo.filter(ImageFilter.GaussianBlur(18)))

    frame = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    fd = ImageDraw.Draw(frame)
    fd.rounded_rectangle(
        (px, py, px + outer_w, py + outer_h),
        radius=outer_r,
        fill=(22, 25, 32, 255),
        outline=(78, 86, 102, 220),
        width=4,
    )
    fd.rounded_rectangle((px + 6, py + 6, px + outer_w - 6, py + outer_h - 6), radius=outer_r - 5, fill=(10, 11, 14, 255))
    canvas = Image.alpha_composite(canvas, frame)

    mask = Image.new("L", (sw, sh), 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, sw, sh), radius=inner_r, fill=255)
    scr_layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    scr_layer.paste(scr, (px + bezel, py + bezel), mask)
    canvas = Image.alpha_composite(canvas, scr_layer)

    di = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    di_w, di_h = int(sw * 0.275), int(sw * 0.078)
    di_x = px + bezel + (sw - di_w) // 2
    di_y = py + bezel + int(sw * 0.032)
    ImageDraw.Draw(di).rounded_rectangle((di_x, di_y, di_x + di_w, di_y + di_h), radius=di_h // 2, fill=(0, 0, 0, 255))
    return Image.alpha_composite(canvas, di)


def draw_header(canvas: Image.Image, kicker: str, lines: list[str], subtitle: str | None = None, kicker_color=(96, 148, 255)) -> Image.Image:
    d = ImageDraw.Draw(canvas)
    fk = sf(34, "Semibold")
    fh = sf(98, "Bold")

    kicker_spaced = "  ".join(list(kicker))
    kb = d.textbbox((0, 0), kicker_spaced, font=fk)
    d.text(((W - (kb[2] - kb[0])) // 2, 165), kicker_spaced, font=fk, fill=(*kicker_color, 255))

    y = 236
    for line in lines:
        b = d.textbbox((0, 0), line, font=fh)
        d.text(((W - (b[2] - b[0])) // 2, y), line, font=fh, fill=(246, 248, 252, 255))
        y += 116

    if subtitle:
        fs = sf(42, "Regular")
        sb = d.textbbox((0, 0), subtitle, font=fs)
        d.text(((W - (sb[2] - sb[0])) // 2, y + 20), subtitle, font=fs, fill=(170, 184, 210, 255))

    return canvas


def main() -> None:
    if len(sys.argv) < 4:
        print("usage: compose.py <work-dir> <symbols-dir> <output-dir>", file=sys.stderr)
        sys.exit(1)

    work_dir, sym_dir, out_dir = sys.argv[1], sys.argv[2], sys.argv[3]
    os.makedirs(out_dir, exist_ok=True)

    raw_paired = clean_iphone_name(os.path.join(work_dir, "raw-paired.png"), (28, 28, 30))
    raw_conflict = clean_iphone_name(os.path.join(work_dir, "raw-conflict.png"), (15, 15, 16))
    raw_unpaired = Image.open(os.path.join(work_dir, "raw-unpaired.png")).convert("RGBA")
    cc_screen = build_control_center_screen(work_dir, sym_dir)

    shots = [
        (
            "01-sync.png",
            draw_framed_phone(
                draw_header(
                    make_bg(glow_xy=(660, 560), glow_rgb=(59, 108, 246), glow_alpha=80),
                    "CLIPSYNC FOR IPHONE",
                    ["One clipboard for", "all your devices"],
                    subtitle="Sync across macOS, iOS, Windows, Linux, and Android",
                ),
                raw_paired,
                top_y=635,
            ),
        ),
        (
            "02-control-center.png",
            draw_framed_phone(
                draw_header(
                    make_bg(glow_xy=(660, 620), glow_rgb=(48, 209, 88), glow_alpha=72),
                    "CONTROL CENTER",
                    ["Sync from anywhere", "in a single tap"],
                    subtitle="Runs in the background without leaving your app",
                    kicker_color=(84, 224, 120),
                ),
                cc_screen,
                top_y=635,
            ),
        ),
        (
            "03-conflict.png",
            draw_framed_phone(
                draw_header(
                    make_bg(glow_xy=(660, 620), glow_rgb=(96, 148, 255), glow_alpha=72),
                    "SMART SYNC",
                    ["Never overwrite your", "clipboard by mistake"],
                ),
                raw_conflict,
                top_y=595,
            ),
        ),
        (
            "04-pair.png",
            draw_framed_phone(
                draw_header(
                    make_bg(glow_xy=(660, 560), glow_rgb=(59, 108, 246), glow_alpha=78),
                    "END-TO-END ENCRYPTED",
                    ["Pair in seconds.", "No account needed."],
                ),
                raw_unpaired,
                top_y=595,
            ),
        ),
    ]

    for filename, canvas in shots:
        canvas.convert("RGB").save(os.path.join(out_dir, filename), "PNG", optimize=True)


if __name__ == "__main__":
    main()
