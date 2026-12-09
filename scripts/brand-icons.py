#!/usr/bin/env python3
"""Makes the Flutter app logo and icons from the web UI images.

Source: server/web/img/snatchpark-icon.png (512x512) and snatchpark-logo.png.
Output: apps/spvpn/assets/brand/. Run: python3 scripts/brand-icons.py
Needs Pillow. Run it again when the web logo changes.
"""
import shutil
from pathlib import Path
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "server/web/img"
OUT = ROOT / "apps/spvpn/assets/brand"
YELLOW = (255, 210, 3, 255)  # brand yellow, #FFD203
SIZE = 1024
# The 512 icon has a thin black rounded border (radius about 70, width 5).
# Keep only the inside of an inset rounded rectangle.
INSET, RADIUS = 7, 64


def clean_square(icon):
    """Returns the icon content on a full yellow square, without the border."""
    mask = Image.new("L", icon.size, 0)
    w, h = icon.size
    ImageDraw.Draw(mask).rounded_rectangle(
        (INSET, INSET, w - 1 - INSET, h - 1 - INSET), RADIUS, fill=255)
    out = Image.new("RGBA", icon.size, YELLOW)
    out.paste(icon, (0, 0), mask)
    return out


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    # Same files as the web UI: in-app logo and the rounded icon.
    shutil.copyfile(SRC / "snatchpark-logo.png", OUT / "snatchpark-logo.png")
    shutil.copyfile(SRC / "snatchpark-icon.png", OUT / "snatchpark-icon.png")
    icon = Image.open(SRC / "snatchpark-icon.png").convert("RGBA")

    # Rounded icon with transparent corners: Windows, Linux, macOS.
    icon.resize((SIZE, SIZE), Image.LANCZOS).save(OUT / "icon-rounded.png", optimize=True)

    # Full-bleed square with no alpha: iOS and Android legacy icons.
    # The OS draws its own corner mask.
    clean = clean_square(icon)
    clean.resize((SIZE, SIZE), Image.LANCZOS).convert("RGB").save(
        OUT / "icon-square.png", optimize=True)

    # Android adaptive icon foreground: content in the 66/108 safe zone,
    # on a transparent canvas. The background is the brand yellow.
    side = SIZE * 64 // 108
    fg = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    fg.alpha_composite(clean.resize((side, side), Image.LANCZOS),
                       ((SIZE - side) // 2, (SIZE - side) // 2))
    fg.save(OUT / "icon-foreground.png", optimize=True)
    print("brand files in", OUT)


if __name__ == "__main__":
    main()
