#!/usr/bin/env python3
"""Generate Skyvan's app icon: a boxy cargo plane seen head-on, on a navy tile.

Writes appicon.png and skyvan.icns (macOS, padded to Apple's icon grid) and
windows/icon.ico (Windows, filling the canvas). Small sizes use simpler drawings
so they stay readable. Needs only Pillow: pip install pillow
"""
import math
import os
from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))

NAVY = (16, 30, 58, 255)
CREAM = (247, 243, 233, 255)
ORANGE = (255, 122, 26, 255)

MAC_BODY = 0.805
WINDOWS_BODY = 1.0
RADIUS = 0.225


def blade(cx, cy, length, tip, waist, degrees):
    a = math.radians(degrees)
    u, n = (math.cos(a), math.sin(a)), (-math.sin(a), math.cos(a))
    r, h, w = tip / 2, length / 2 - tip / 2, waist / 2
    at = lambda s, t: (cx + u[0] * s + n[0] * t, cy + u[1] * s + n[1] * t)
    end = lambda side: [at(side * (h + r * math.sin(k * math.pi / 24)), -side * r * math.cos(k * math.pi / 24))
                        for k in range(25)]
    return [at(0, -w), *end(1), at(0, w), *end(-1)]


def draw_plane(d, detail, place):
    def box(x, y, w, h, r, fill=CREAM):
        (x0, y0), (x1, y1) = place(x, y), place(x + w, y + h)
        d.rounded_rectangle([x0, y0, x1, y1], radius=r * place.scale, fill=fill)

    def dot(x, y, r, fill):
        (x0, y0), (x1, y1) = place(x - r, y - r), place(x + r, y + r)
        d.ellipse([x0, y0, x1, y1], fill=fill)

    if detail == "small":
        box(64, 356, 896, 112, 40)
        box(256, 192, 128, 200, 40)
        box(640, 192, 128, 200, 40)
        box(256, 400, 512, 432, 104)
        box(336, 528, 136, 128, 20, NAVY)
        box(552, 528, 136, 128, 20, NAVY)
        return

    box(92, 388, 840, 76, 38)
    box(314, 236, 76, 190, 38)
    box(634, 236, 76, 190, 38)
    box(346, 410, 332, 378, 76)
    for x, tilt in ((220, 45), (804, -45)):
        box(x - 26, 440, 52, 80, 0)
        dot(x, 566, 72, CREAM)
        if detail == "full":
            d.polygon([place(*p) for p in blade(x, 566, 264, 92, 48, tilt)], fill=NAVY)
            d.polygon([place(*p) for p in blade(x, 566, 232, 60, 16, tilt)], fill=CREAM)
        dot(x, 566, 34 if detail == "full" else 40, ORANGE)
    for window in ([(398, 494), (482, 494), (470, 582), (378, 582)],
                   [(626, 494), (542, 494), (554, 582), (646, 582)]):
        points = [place(*p) for p in window]
        d.polygon(points, fill=NAVY)
        for p, q in zip(points, points[1:] + points[:1]):
            d.line([p, q], fill=NAVY, width=round(24 * place.scale))
        for x, y in window:
            dot(x, y, 12, NAVY)


def render(px, body):
    shown = px * body
    detail, zoom = ("full", 1) if shown >= 52 else ("mid", 1.06) if shown >= 26 else ("small", 0.96)
    ss = max(4, 2048 // px)
    big = px * ss
    tile = big * body
    pad = (big - tile) / 2
    img = Image.new("RGBA", (big, big), NAVY[:3] + (0,))
    d = ImageDraw.Draw(img)
    d.rounded_rectangle([pad, pad, big - pad - 1, big - pad - 1], radius=tile * RADIUS, fill=NAVY)
    scale = tile * zoom / 1024
    place = lambda x, y: (big / 2 + (x - 512) * scale, big / 2 + (y - 512) * scale)
    place.scale = scale
    draw_plane(d, detail, place)
    return img.resize((px, px), Image.LANCZOS)


def save_all(path, sizes, body):
    images = [render(px, body) for px in sorted(sizes, reverse=True)]
    images[0].save(path, sizes=[(px, px) for px in sizes] if path.endswith(".ico") else None,
                   append_images=images[1:])
    print("wrote", path)


def main():
    render(1024, MAC_BODY).save(os.path.join(HERE, "appicon.png"))
    print("wrote", os.path.join(HERE, "appicon.png"))
    save_all(os.path.join(HERE, "skyvan.icns"), [16, 32, 64, 128, 256, 512, 1024], MAC_BODY)
    save_all(os.path.join(HERE, "windows", "icon.ico"), [16, 20, 24, 32, 40, 48, 64, 128, 256], WINDOWS_BODY)


if __name__ == "__main__":
    main()
