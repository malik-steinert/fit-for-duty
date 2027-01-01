#!/usr/bin/env python3
"""Draw the app icon: a uniform seen from the front, with three rank pips and a badge that says "fit".

Writes the SVG and the PNG sizes a web app manifest needs into ui/public. Needs Pillow. The PNGs are drawn from the same
numbers as the SVG, four times as large, then shrunk. Plain shapes and colours only: no insignia of any existing franchise.
"""
import pathlib

from PIL import Image, ImageDraw

OUT = pathlib.Path(__file__).resolve().parent.parent / "ui" / "public"
SHIRT, YOKE, COLLAR, METAL = "#1f7f95", "#15181d", "#2a3038", "#d9a441"
SHOULDER, DIP = 150, 330  # the yoke ends at this height at the sides and is pulled towards DIP in the middle
CHECK = [(-42, -4), (-10, 28), (46, -40)]  # around the centre of the badge

# Where the pips and the badge sit: (pips, their radius, centre of the badge, its size).
CORNER = ([(352, 92), (398, 74), (444, 56)], 17, (170, 330), 1.0)
SAFE = ([(316, 150), (356, 134), (396, 118)], 15, (176, 326), 0.9)  # inside the circle a launcher may cut out


def svg(corner, layout):
    pips, radius, (x, y), size = layout
    dots = "".join(f'<circle cx="{px}" cy="{py}" r="{radius}" fill="{METAL}"/>' for px, py in pips)
    check = " ".join(f"{'ML'[i > 0]}{x + dx * size:g} {y + dy * size:g}" for i, (dx, dy) in enumerate(CHECK))
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">
  <clipPath id="shape"><rect width="512" height="512" rx="{corner}"/></clipPath>
  <g clip-path="url(#shape)">
    <rect width="512" height="512" fill="{SHIRT}"/>
    <path d="M0 0H512V{SHOULDER}Q256 {DIP} 0 {SHOULDER}Z" fill="{YOKE}"/>
    <path d="M176 0Q256 96 336 0Z" fill="{COLLAR}"/>
  </g>
  {dots}
  <ellipse cx="{x}" cy="{y}" rx="{82 * size:g}" ry="{54 * size:g}" fill="{METAL}"/>
  <path d="{check}" fill="none" stroke="{YOKE}" stroke-width="{26 * size:g}" stroke-linecap="round" stroke-linejoin="round"/>
</svg>
"""


def curve(start, control, end, steps=64):
    """The points of a quadratic curve, as the Q of an SVG path draws it."""
    return [tuple((1 - t) ** 2 * a + 2 * t * (1 - t) * b + t * t * c for a, b, c in zip(start, control, end))
            for t in (i / steps for i in range(steps + 1))]


def png(size, corner, layout):
    pips, radius, (x, y), scale = layout
    f = 4 * size / 512  # drawn four times as large
    side = round(512 * f)
    at = lambda points: [(px * f, py * f) for px, py in points]
    picture = Image.new("RGBA", (side, side), SHIRT)
    draw = ImageDraw.Draw(picture)
    draw.polygon(at([(0, 0), (512, 0), *curve((512, SHOULDER), (256, DIP), (0, SHOULDER))]), YOKE)
    draw.polygon(at(curve((176, 0), (256, 96), (336, 0))), COLLAR)
    for px, py in pips:
        draw.ellipse(((px - radius) * f, (py - radius) * f, (px + radius) * f, (py + radius) * f), METAL)
    draw.ellipse(((x - 82 * scale) * f, (y - 54 * scale) * f, (x + 82 * scale) * f, (y + 54 * scale) * f), METAL)
    check, half = [(x + dx * scale, y + dy * scale) for dx, dy in CHECK], 13 * scale
    draw.line(at(check), YOKE, round(2 * half * f))
    for px, py in check:  # round ends and a round joint
        draw.ellipse(((px - half) * f, (py - half) * f, (px + half) * f, (py + half) * f), YOKE)
    shape = Image.new("L", (side, side), 0)
    ImageDraw.Draw(shape).rounded_rectangle((0, 0, side - 1, side - 1), corner * f, 255)
    picture.putalpha(shape)
    return picture.resize((size, size), Image.Resampling.LANCZOS)


if __name__ == "__main__":
    (OUT / "icon.svg").write_text(svg(112, CORNER))
    png(192, 112, CORNER).save(OUT / "icon-192.png", optimize=True)
    png(512, 112, CORNER).save(OUT / "icon-512.png", optimize=True)
    png(512, 0, SAFE).save(OUT / "icon-maskable-512.png", optimize=True)  # launchers cut their own shape out of the full square
    png(180, 0, CORNER).convert("RGB").save(OUT / "apple-touch-icon.png", optimize=True)
