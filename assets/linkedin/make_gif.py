#!/usr/bin/env python3
"""Render the LinkedIn animated GIF (1200x627) from RESULTS.md.

One single scene: the chart, highlight, caption and stat blocks all
animate into the same composition and stay there — no scene changes.

Style: minimal white ground, black Inter headlines, JetBrains Mono
kickers, cyan and mint accents, hairline grids. No branding in-frame.

Usage:  pip install Pillow && python3 assets/linkedin/make_gif.py
Outputs next to this file: json-vs-protobuf-linkedin.gif (+ poster PNG
of the completed scene). Fonts are downloaded once to /tmp/gif-fonts
(Inter + JetBrains Mono); DejaVu is the offline fallback.
"""
import math
import os
import re
import urllib.request

from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
OUT = os.path.dirname(os.path.abspath(__file__))
W, H, FPS = 1200, 627, 12

WHITE = (255, 255, 255)
OFFWHITE = (245, 245, 245)
BLACK = (5, 5, 5)
GRID = (229, 229, 229)
GREY = (102, 102, 102)
DARKGREY = (51, 51, 51)
CYAN = (0, 214, 214)
CYAN_DARK = (0, 150, 165)
TEAL = (0, 90, 100)
MINT = (0, 255, 157)
RED = (235, 60, 60)

FONTS = {
    "Inter.ttf": "https://github.com/google/fonts/raw/main/ofl/inter/Inter%5Bopsz%2Cwght%5D.ttf",
    "JetBrainsMono.ttf": "https://github.com/google/fonts/raw/main/ofl/jetbrainsmono/JetBrainsMono%5Bwght%5D.ttf",
}
FONTDIR = "/tmp/gif-fonts"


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
    x, y = xy
    for ch in text:
        draw.text((x, y), ch, font=font, fill=fill)
        x += draw.textlength(ch, font=font) + tracking
    return x


def human(ns):
    if ns >= 1e6:
        return f"{ns/1e6:.2f}".rstrip("0").rstrip(".") + " ms"
    if ns >= 1e3:
        return f"{ns/1e3:.1f} µs"
    return f"{ns:.0f} ns"

# --- data (parsed from RESULTS.md, never hardcoded) --------------------

ROWS = [
    ("vtprotobuf", "VTPROTOBUF", "protobuf"),
    ("goccy", "GOCCY · JSON", "json"),
    ("sonic", "SONIC · JSON", "json"),
    ("easyjson", "EASYJSON", "json"),
    ("protobuf", "PROTOBUF (OFFICIAL)", "protobuf"),
    ("protobuf-arena", "PROTOBUF-ARENA (EXP.)", "arena"),
    ("fxamacker", "FXAMACKER · CBOR", "cbor"),
    ("stdjson", "ENCODING/JSON", "json"),
]

CBOR = (148, 103, 189)
CBOR_LIGHT = (197, 176, 213)

STATS = [
    ("16×", "NUMERIC PAYLOADS", "protobuf vs stdlib JSON\non telemetry data"),
    ("½", "THE WIRE BYTES", "structured data,\nbefore gzip"),
    ("2", "ALLOCS / MARSHAL", "vtprotobuf — flat at\nevery payload size"),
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


def ease(t):
    return 1 - (1 - max(0.0, min(1.0, t))) ** 3


def mix(c1, c2, t):
    t = max(0.0, min(1.0, t))
    return tuple(int(a + (b - a) * t) for a, b in zip(c1, c2))


def gradient_bar(draw, x, y, w, h, c_left, c_right):
    steps = max(int(w) // 2, 1)
    for i in range(steps):
        xx = x + i * (w / steps)
        draw.rectangle([xx, y, xx + w / steps + 1, y + h], fill=mix(c_left, c_right, i / steps))


# --- single scene ---------------------------------------------------------

BAR_X, BAR_W = 304, 428
TOP, ROW_H, BAR_H = 200, 40, 26
STATS_X = 902


def base():
    img = Image.new("RGB", (W, H), WHITE)
    d = ImageDraw.Draw(img)
    for gx in range(0, W, 60):
        d.line([(gx, 0), (gx, H)], fill=(242, 242, 242))
    d.rectangle([0, 0, W, 4], fill=BLACK)
    track(d, (40, 24), "GO // PERFORMANCE BENCHMARKS", mono(17, 700), BLACK, 3)
    d.text((W - 40, 24), "GO 1.27 · RYZEN 7 5700U · AMD64", font=mono(13, 500), fill=GREY, anchor="ra")
    d.text((38, 54), "JSON · CBOR vs PROTOBUF IN GO.", font=inter(50, 800), fill=BLACK)
    d.rectangle([40, 128, 150, 134], fill=CYAN)
    track(d, (40, 150), "ROUND-TRIP TIME — E-COMMERCE ORDER · 968 B JSON · SHORTER IS FASTER", mono(15, 700), TEAL, 1)
    # legend, static
    lx = BAR_X + BAR_W - 296
    d.rectangle([lx, TOP - 28, lx + 12, TOP - 16], fill=CBOR)
    d.text((lx + 18, TOP - 30), "CBOR", font=mono(12, 700), fill=CBOR)
    d.rectangle([lx + 118, TOP - 28, lx + 130, TOP - 16], fill=CYAN_DARK)
    d.text((lx + 136, TOP - 30), "PROTOBUF", font=mono(12, 700), fill=CYAN_DARK)
    d.rectangle([lx + 236, TOP - 28, lx + 248, TOP - 16], fill=DARKGREY)
    d.text((lx + 254, TOP - 30), "JSON", font=mono(12, 700), fill=GREY)
    for frac in (0.25, 0.5, 0.75, 1.0):
        gx = BAR_X + BAR_W * frac
        d.line([(gx, TOP - 8), (gx, TOP + ROW_H * len(ROWS) - 16)], fill=GRID)
    # stats column divider + heading, static
    d.line([(872, 196), (872, 500)], fill=GRID, width=2)
    track(d, (STATS_X, 178), "ALSO MEASURED", mono(13, 700), GREY, 2)
    # footer, static for the whole animation
    d.rectangle([0, 552, W, H], fill=BLACK)
    track(d, (40, 568), "FULL BENCHMARKS — 11 CODECS × 5 PAYLOADS", mono(15, 700), MINT, 1)
    d.text((40, 594), "github.com/egor-denysenko/golang-protobuf-json", font=mono(17, 700), fill=WHITE)
    d.text((W - 40, 594), "OPEN DATA · REPRODUCIBLE", font=mono(13, 500), fill=(170, 170, 170), anchor="ra")
    return img

def draw_scene(vals, maxv, bar_prog, hi_alpha, caption_p, stat_prog, pulse=0.0):
    img = base()
    d = ImageDraw.Draw(img)
    hi_col = mix(WHITE, RED, hi_alpha * (0.85 + 0.15 * pulse))
    for i, ((codec, label, fam), v) in enumerate(zip(ROWS, vals)):
        y = TOP + i * ROW_H
        p = bar_prog[i]
        d.text((BAR_X - 16, y + 5), label, font=mono(16, 700 if i == 0 else 500),
               fill=BLACK if p > 0.15 else GREY, anchor="ra")
        d.rectangle([BAR_X, y, BAR_X + BAR_W, y + BAR_H], fill=OFFWHITE)
        bw = BAR_W * (v / maxv) * p
        if bw > 2:
            if fam == "arena":
                gradient_bar(d, BAR_X, y, bw, BAR_H, (178, 58, 143), (227, 154, 195))
            elif fam == "cbor":
                gradient_bar(d, BAR_X, y, bw, BAR_H, CBOR, CBOR_LIGHT)
            elif fam == "protobuf":
                gradient_bar(d, BAR_X, y, bw, BAR_H, CYAN_DARK, MINT)
            else:
                gradient_bar(d, BAR_X, y, bw, BAR_H, DARKGREY, (136, 136, 136))
        if p > 0.05:
            d.text((BAR_X + bw + 14, y + 4), human(v * p), font=mono(18, 700), fill=BLACK)
        if codec in ("goccy", "protobuf") and hi_alpha > 0.02:
            d.rectangle([BAR_X - 4, y - 4, BAR_X + BAR_W + 4, y + BAR_H + 4], outline=hi_col, width=3)
    # caption under the chart, slides/fades in once and stays
    if caption_p > 0.02:
        col = mix(WHITE, (190, 30, 30), caption_p)
        y = 522 - int((1 - ease(caption_p)) * 10)
        d.rectangle([40, y + 2, 48, y + 20], fill=mix(WHITE, RED, caption_p))
        d.text((58, y), f"OFFICIAL PROTOBUF ({human(vals[4])}) LOSES TO GOCCY JSON ({human(vals[1])}) HERE",
               font=mono(16, 700), fill=col)
    # stat blocks, slide/fade in one by one and stay
    for i, ((big, label, sub), p) in enumerate(zip(STATS, stat_prog)):
        if p <= 0.02:
            continue
        x = STATS_X + int((1 - ease(p)) * 28)
        y = 214 + i * 104
        d.rectangle([x, y, x + 228, y + 5], fill=mix(WHITE, CYAN if i % 2 == 0 else BLACK, p))
        d.text((x, y + 12), big, font=inter(46, 800), fill=mix(WHITE, BLACK, p))
        d.text((x + 86, y + 20), label, font=mono(12, 700), fill=mix(WHITE, BLACK, p))
        for j, ln in enumerate(sub.split("\n")):
            d.text((x + 86, y + 40 + j * 16), ln, font=inter(12, 500), fill=mix(WHITE, GREY, p))
    return img



def arena_medium_rt(proto_rt):
    """Arena per-message round-trip (results/arena.txt), scaled by its
    in-harness heap control onto the RESULTS protobuf baseline, exactly
    as in cmd/charts. Falls back to the protobuf value if absent."""
    best = {}
    try:
        lines = open(os.path.join(ROOT, "results", "arena.txt")).read().splitlines()
    except OSError:
        return proto_rt
    for ln in lines:
        m = re.match(r"Benchmark(RoundTripArena/MediumOrder/(?:Heap|ArenaPerMessage))-\d+\s+\d+\s+([\d.]+) ns/op", ln)
        if m:
            v = float(m.group(2))
            if m.group(1) not in best or v < best[m.group(1)]:
                best[m.group(1)] = v
    heap = best.get("RoundTripArena/MediumOrder/Heap")
    arena = best.get("RoundTripArena/MediumOrder/ArenaPerMessage")
    if not heap or not arena:
        return proto_rt
    return proto_rt * arena / heap

def build_frames():
    telemetry = roundtrips("Telemetry")
    STATS[0] = (f"{round(telemetry['stdjson'] / telemetry['protobuf'])}×",) + STATS[0][1:]
    medium = roundtrips("MediumOrder")
    vals = []
    for c, _, _ in ROWS:
        if c == "protobuf-arena":
            vals.append(arena_medium_rt(medium["protobuf"]))
        else:
            vals.append(medium[c])
    maxv = max(vals)
    frames = []
    for f in range(72):
        bar_prog = [ease((f - 2 - i * 2) / 14) for i in range(len(ROWS))]
        hi = ease((f - 30) / 8)
        cap = ease((f - 34) / 8)
        stats = [ease((f - 40 - i * 6) / 10) for i in range(len(STATS))]
        pulse = math.sin(f / 3.0) if f >= 58 else 0.0
        frames.append(draw_scene(vals, maxv, bar_prog, hi, cap, stats, pulse))
    # smooth loop: blend the completed scene back into the first frame
    first, final = frames[0], frames[-1]
    for k in range(1, 5):
        frames.append(Image.blend(final, first, k / 5))
    poster = frames[64]  # completed scene, everything visible
    return frames, poster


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


