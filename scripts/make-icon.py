#!/usr/bin/env python3
"""Draws the Veritmo icon (five equalizer bars: rhythm) and writes the files internal/launcher/assets embeds.

  python3 scripts/make-icon.py            # veritmo.png (1024), veritmo.ico (16..256), veritmo.icns (macOS only: needs iconutil)

The outputs are committed so that building needs neither Python nor iconutil; this script is the source of the drawing.
"""
import os
import shutil
import subprocess
import sys
import tempfile

from PIL import Image, ImageDraw

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "launcher", "assets")
ACCENT = (110, 196, 164)      # --lab-accent of the setup page
BG_TOP, BG_BOTTOM = (22, 40, 46), (8, 16, 19)
SS = 2                          # supersampling, for clean edges


def draw(size=1024):
    s = size * SS
    img = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    # background: a rounded square with a soft vertical gradient (the macOS icon grid leaves ~10 % around it)
    pad = int(s * 0.06)
    bg = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    grad = Image.new("RGBA", (s, s))
    gp = grad.load()
    for y in range(s):
        t = y / (s - 1)
        c = tuple(int(BG_TOP[i] + (BG_BOTTOM[i] - BG_TOP[i]) * t) for i in range(3)) + (255,)
        for x in range(s):
            gp[x, y] = c
    mask = Image.new("L", (s, s), 0)
    ImageDraw.Draw(mask).rounded_rectangle((pad, pad, s - pad, s - pad), radius=int(s * 0.22), fill=255)
    bg.paste(grad, (0, 0), mask)
    img = Image.alpha_composite(img, bg)
    # five bars, the middle one the tallest, rounded ends, in the accent colour
    heights = [0.30, 0.52, 0.74, 0.46, 0.24]
    bar_w = s * 0.085
    gap = s * 0.052
    total = bar_w * 5 + gap * 4
    x0 = (s - total) / 2
    base = s * 0.5
    d = ImageDraw.Draw(img)
    for i, h in enumerate(heights):
        x = x0 + i * (bar_w + gap)
        half = s * h * 0.5
        d.rounded_rectangle((x, base - half, x + bar_w, base + half), radius=bar_w / 2, fill=ACCENT + (255,))
    return img.resize((size, size), Image.LANCZOS)


def main():
    os.makedirs(OUT, exist_ok=True)
    big = draw(1024)
    big.save(os.path.join(OUT, "veritmo.png"))
    big.save(os.path.join(OUT, "veritmo.ico"), sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])
    if shutil.which("iconutil") is None:
        print("iconutil not found: veritmo.icns not written (run this on macOS to refresh it)", file=sys.stderr)
        return
    with tempfile.TemporaryDirectory() as tmp:
        iconset = os.path.join(tmp, "veritmo.iconset")
        os.makedirs(iconset)
        for base in (16, 32, 128, 256, 512):
            big.resize((base, base), Image.LANCZOS).save(os.path.join(iconset, f"icon_{base}x{base}.png"))
            big.resize((base * 2, base * 2), Image.LANCZOS).save(os.path.join(iconset, f"icon_{base}x{base}@2x.png"))
        subprocess.run(["iconutil", "-c", "icns", iconset, "-o", os.path.join(OUT, "veritmo.icns")], check=True)


if __name__ == "__main__":
    main()
