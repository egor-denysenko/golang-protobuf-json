#!/usr/bin/env python3
"""Render the LinkedIn animated GIF (1200x627) from RESULTS.md.

Style follows https://r3f.co.uk/: white ground, black Inter headlines,
JetBrains Mono kickers, cyan (#00FFFF/#00CCCC) and mint (#00FF9D)
accents, hairline #E5E5E5 grids.

Usage:  pip install Pillow && python3 assets/linkedin/make_gif.py
Outputs next to this file: json-vs-protobuf-linkedin.gif (+ poster PNG).
Fonts are downloaded once to /tmp/r3f-fonts (Inter + JetBrains Mono,
both variable fonts); DejaVu is the offline fallback.
"""
import math
import os
import re
import urllib.request

from PIL import Image, ImageDraw, ImageFont  # noqa: E402

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
OUT = os.path.dirname(os.path.abspath(__file__))
W, H, FPS = 1200, 627, 12

# r3f.co.uk palette (index CSS custom properties + accents)
WHITE = (255, 255, 255)
OFFWHITE = (245, 245, 245)
BLACK = (5, 5, 5)
GRID = (229, 229, 229)
GREY = (102, 102, 102)
DARKGREY = (51, 51, 51)
CYAN = (0, 204, 204)
CYAN_DARK = (0, 150, 165)
TEAL = (0, 90, 100)
MINT = (0, 255, 157)
RED = (255, 77, 77)

FONTS = {
    "Inter.ttf": "https://github.com/google/fonts/raw/main/ofl/inter/Inter%5Bopsz%2Cwght%5D.ttf",
    "JetBrainsMono.ttf": "https://github.com/google/fonts/raw/main/ofl/jetbrainsmono/JetBrainsMono%5Bwght%5D.ttf",
}
FONTDIR = "/tmp/r3f-fonts"


def font_path(name):
    os.makedirs(FONTDIR, exist_ok=True)
    p = os.path.join(FONTDIR, name)
    if not os.path.exists(p):
        try:
            urllib.request.urlretrieve(FONTS[name], p)
        except Exception:
            pass
    if os.path.exists(p):
        return p
    return "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf" if "Inter" in name \
        else "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf"


def inter(size, weight=700):
    f = ImageFont.truetype(font_path("Inter.ttf"), size)
    try:
        f.set_variation_by_axes([32, weight])
    except Exception:
        pass
    return f


def mono(size, weight=500):
    f = ImageFont.truetype(font_path("JetBrainsMono.ttf"), size)
    try:
        f.set_variation_by_axes([weight])
    except Exception:
        pass
    return f


def track(draw, xy, text, font, fill, tracking=2):
    """Draw text with manual letter-tracking (r3f kickers use +0.1em)."""
    x, y = xy
    for ch in text:
        draw.text((x, y), ch, font=font, fill=fill)
        x += draw.textlength(ch, font=font) + tracking
    return x


def track_width(draw, text, font, tracking=2):
    return sum(draw.textlength(c, font=font) + tracking for c in text)


def human(ns):
    if ns >= 1e6:
        return f"{ns/1e6:.2f}".rstrip("0").rstrip(".") + " ms"
    if ns >= 1e3:
        return f"{ns/1e3:.1f} µs"
    return f"{ns:.0f} ns"

# --- data (parsed from RESULTS.md, never hardcoded) --------------------

# Display rows in MediumOrder order; telemetry morph reuses the same rows.
ROWS = [
    ("vtprotobuf", "VTPROTOBUF", "protobuf"),
    ("goccy", "GOCCY · JSON", "json"),
    ("easyjson", "EASYJSON", "json"),
    ("sonic", "SONIC · JSON", "json"),
    ("protobuf", "PROTOBUF (OFFICIAL)", "protobuf"),
    ("stdjson", "ENCODING/JSON", "json"),
]


def roundtrips(scenario):
    text = open(os.path.join(ROOT, "RESULTS.md")).read()
    sec = re.search(rf"## {scenario}\b(.*?)(?=\n## |\Z)", text, re.S).group(1)
    out = {}
    for line in sec.splitlines():
        if line.startswith("| ") and "Codec" not in line and "---" not in line:
            f = [x.strip() for x in line.strip("|").split("|")]
            out[f[0]] = float(f[12])
    return out


def lerp(a, b, t):
    return a + (b - a) * t


def ease(t):
    return 1 - (1 - t) ** 3


def mix(c1, c2, t):
    return tuple(int(lerp(a, b, t)) for a, b in zip(c1, c2))


def gradient_bar(draw, x, y, w, h, c_left, c_right):
    steps = max(int(w) // 2, 1)
    for i in range(steps):
        xx = x + i * (w / steps)
        draw.rectangle([xx, y, xx + w / steps + 1, y + h], fill=mix(c_left, c_right, i / steps))


# --- frame rendering -----------------------------------------------------

BAR_X, BAR_W = 318, 640
TOP, ROW_H, BAR_H = 196, 52, 30


def base(scene_label, footer_text, footer_sub=""):
    img = Image.new("RGB", (W, H), WHITE)
    d = ImageDraw.Draw(img)
    # faint grid paper, r3f style
    for gx in range(0, W, 60):
        d.line([(gx, 0), (gx, H)], fill=(242, 242, 242))
    d.rectangle([0, 0, W, 4], fill=BLACK)
    track(d, (40, 24), "R3F // GO PERFORMANCE", mono(17, 700), BLACK, 3)
    d.text((W - 40, 24), "GO 1.27 · RASPBERRY PI 4 · ARM64", font=mono(13, 500), fill=GREY, anchor="ra")
    d.text((38, 54), "JSON vs PROTOBUF IN GO.", font=inter(52, 800), fill=BLACK)
    d.rectangle([40, 128, 150, 134], fill=CYAN)
    track(d, (40, 148), scene_label, mono(16, 700), TEAL, 2)
    d.text((W - 40, 148), "ROUND-TRIP — SHORTER IS FASTER", font=mono(13, 500), fill=GREY, anchor="ra")
    # vertical log-ish gridlines at 25/50/75/100% of bar area
    for frac in (0.25, 0.5, 0.75, 1.0):
        gx = BAR_X + BAR_W * frac
        d.line([(gx, TOP - 8), (gx, TOP + ROW_H * 6 - 14)], fill=GRID)
    # footer band
    d.rectangle([0, 540, W, H], fill=BLACK)
    track(d, (40, 560), footer_text, mono(18, 700), WHITE, 1)
    if footer_sub:
        d.text((40, 590), footer_sub, font=inter(15, 500), fill=(170, 170, 170))
    return img


def draw_bars(img, vals, maxv, progress, focus=None):
    """vals: list of ns values in ROWS order. progress: per-row 0..1 list."""
    d = ImageDraw.Draw(img)
    for i, ((codec, label, fam), v) in enumerate(zip(ROWS, vals)):
        y = TOP + i * ROW_H
        p = progress[i]
        bw = max(BAR_W * (v / maxv) * p, 0)
        name_col = BLACK if p > 0.15 else GREY
        d.text((BAR_X - 16, y + 5), label, font=mono(16, 700 if i == 0 else 500), fill=name_col, anchor="ra")
        d.rectangle([BAR_X, y, BAR_X + BAR_W, y + BAR_H], fill=OFFWHITE)
        if bw > 2:
            if fam == "protobuf":
                gradient_bar(d, BAR_X, y, bw, BAR_H, CYAN_DARK, MINT)
            else:
                gradient_bar(d, BAR_X, y, bw, BAR_H, DARKGREY, (136, 136, 136))
        shown = v * p
        if p > 0.05:
            d.text((BAR_X + bw + 14, y + 4), human(shown), font=mono(18, 700), fill=BLACK)
        if focus and codec in focus:
            d.rectangle([BAR_X - 4, y - 4, BAR_X + BAR_W + 4, y + BAR_H + 4], outline=RED, width=3)
    lx = BAR_X + BAR_W - 196
    d.rectangle([lx, TOP - 28, lx + 12, TOP - 16], fill=CYAN_DARK)
    d.text((lx + 18, TOP - 30), "PROTOBUF", font=mono(12, 700), fill=CYAN_DARK)
    d.rectangle([lx + 118, TOP - 28, lx + 130, TOP - 16], fill=DARKGREY)
    d.text((lx + 136, TOP - 30), "JSON", font=mono(12, 700), fill=GREY)
    return img

def end_card(t):
    """Black end card, t=0..1 slide/fade progress for the stat blocks."""
    img = Image.new("RGB", (W, H), WHITE)
    d = ImageDraw.Draw(img)
    d.rectangle([0, 0, W, 4], fill=BLACK)
    track(d, (40, 24), "R3F // GO PERFORMANCE", mono(17, 700), BLACK, 3)
    d.text((38, 54), "THE FIX IS CODE GENERATION.", font=inter(46, 800), fill=BLACK)
    d.rectangle([40, 122, 150, 128], fill=CYAN)
    stats = [
        ("5.6×", "FASTER ROUND-TRIPS", "vtprotobuf vs encoding/json"),
        ("16×", "ON NUMERIC PAYLOADS", "packed protobuf vs JSON text"),
        ("½", "THE WIRE BYTES", "structured data, before gzip"),
        ("2", "ALLOCS PER MARSHAL", "flat at every payload size"),
    ]
    x0, cw = 40, 272
    for i, (big, label, sub) in enumerate(stats):
        lt = max(0.0, min(1.0, t * 1.6 - i * 0.15))
        x = x0 + i * cw
        y = 200 + int((1 - ease(lt)) * 26)
        d.rectangle([x, y, x + 240, y + 6], fill=CYAN if i % 2 == 0 else BLACK)
        d.text((x, y + 22), big, font=inter(74, 800), fill=mix(WHITE, BLACK, lt))
        track(d, (x, y + 112), label, mono(14, 700), mix(WHITE, BLACK, lt), 1)
        d.text((x, y + 140), sub, font=inter(14, 500), fill=mix(WHITE, GREY, lt))
    d.rectangle([0, 430, W, H], fill=BLACK)
    track(d, (40, 462), "FULL BENCHMARKS — 9 CODECS × 5 PAYLOADS", mono(18, 700), MINT, 1)
    d.text((40, 498), "github.com/tillknuesting/golang-protobuf-json", font=mono(20, 700), fill=WHITE)
    d.text((40, 540), "We scale Go systems. R3F — Refactor the Future.", font=inter(17, 500), fill=(170, 170, 170))
    d.text((W - 40, 540), "r3f.co.uk", font=mono(17, 700), fill=CYAN, anchor="ra")
    return img


def build_frames():
    medium = roundtrips("MediumOrder")
    telemetry = roundtrips("Telemetry")
    med = [medium[c] for c, _, _ in ROWS]
    tel = [telemetry[c] for c, _, _ in ROWS]
    med_max, tel_max = max(med), max(tel)
    frames = []

    label1 = "SCENE 01 — E-COMMERCE ORDER · 968 B JSON"
    foot1 = "EVERYDAY API PAYLOAD — MARSHAL + UNMARSHAL PER ORDER."
    foot1b = "OFFICIAL PROTOBUF LOSES TO GOCCY JSON — ON AN ORDINARY ORDER."
    # 1) bars grow, staggered (frames 0..23)
    for f in range(24):
        prog = [ease(max(0.0, min(1.0, (f - i * 2) / 13))) for i in range(len(ROWS))]
        frames.append(draw_bars(base(label1, foot1), med, med_max, prog))
    # 2) hold + highlight goccy vs official protobuf (24..43)
    for f in range(20):
        img = base(label1, foot1b, "Reflection costs more than the extra JSON bytes. Implementation > format.")
        focus = {"goccy", "protobuf"} if f >= 4 else None
        frames.append(draw_bars(img, med, med_max, [1.0] * 6, focus=focus))
    label2 = "SCENE 02 — TELEMETRY · 6,000 NUMBERS"
    # 3) morph to telemetry, log-interpolate widths & counters (44..61)
    for f in range(18):
        t = ease(f / 17)
        vals = [math.exp(lerp(math.log(a), math.log(b), t)) for a, b in zip(med, tel)]
        mx = math.exp(lerp(math.log(med_max), math.log(tel_max), t))
        frames.append(draw_bars(base(label2, "SAME CODECS. NOW THE PAYLOAD IS NUMBERS."), vals, mx, [1.0] * 6))
    # 4) hold telemetry verdict (62..79)
    for _ in range(18):
        img = base(label2, "PROTOBUF: 16× FASTER THAN STDLIB JSON HERE.",
                   "JSON pays for parsing 6,000 decimal numbers. Protobuf copies packed bytes.")
        frames.append(draw_bars(img, tel, tel_max, [1.0] * 6, focus={"protobuf", "stdjson"}))
    # 5) end card (80..95)
    for f in range(16):
        frames.append(end_card(f / 10))
    return frames, draw_bars(base(label1, foot1), med, med_max, [1.0] * 6)


def main():
    frames, poster = build_frames()
    gif = os.path.join(OUT, "json-vs-protobuf-linkedin.gif")
    poster_path = os.path.join(OUT, "json-vs-protobuf-linkedin-poster.png")
    frames[0].save(gif, save_all=True, append_images=frames[1:],
                   duration=int(1000 / FPS), loop=0, optimize=True)
    poster.save(poster_path, optimize=True)
    print(f"wrote {gif} ({os.path.getsize(gif)/1e6:.2f} MB, {len(frames)} frames, {W}x{H})")
    print(f"wrote {poster_path} ({os.path.getsize(poster_path)/1e3:.0f} KB)")


if __name__ == "__main__":
    main()


