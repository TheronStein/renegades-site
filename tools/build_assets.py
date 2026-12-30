#!/usr/bin/env python3
# tools/build_assets.py
# System: renegades-site
# Builds the site's crest and wordmark images, favicons, Open Graph card, torn-cloth mask and web fonts from art/ into static/.
"""Build the Renegades website's static assets from ``art/``.

Sources (committed, not embedded in the binary):

- ``art/renegades-crest.png``: the clan crest, 1254x1254 RGBA, copied
  unchanged from ChaosCore Arena ``art/clans/renegades.png`` (identical to its
  ``build/crests/source/renegades_gold.png``).
- ``art/renegades-wordmark.png``: matching transparent clan lettering.
- ``art/fonts/Kanit-*.ttf`` + ``art/fonts/OFL.txt``: Kanit from Google Fonts
  (github.com/google/fonts, ofl/kanit), SIL Open Font License.

Everything is written under ``static/`` and committed, so the Go build needs
none of these tools. Run from the repo root::

    nix shell --impure --expr 'with import <nixpkgs> {}; python3.withPackages
        (p: [p.pillow p.fonttools p.brotli])' -c python3 tools/build_assets.py
"""

from __future__ import annotations

import random
import shutil
from pathlib import Path

from fontTools import subset
from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = Path(__file__).resolve().parent.parent
ART = ROOT / "art"
CREST = ART / "renegades-crest.png"
WORDMARK = ART / "renegades-wordmark.png"
FONTS = ART / "fonts"
IMG = ROOT / "static" / "img"
WEBFONTS = ROOT / "static" / "fonts"

# Crest widths for srcset (header mark, cards, hero) and a PNG for other uses.
CREST_WEBP_WIDTHS = (96, 320, 640, 1024)
CREST_PNG_WIDTH = 512
WEBP_QUALITY = 88

# Palette shared with static/style.css.
VOID = (7, 4, 5)
BLOOD = (110, 8, 16)
CRIMSON = (200, 20, 31)
GOLD = (255, 190, 52)
GOLD_PALE = (255, 227, 161)

OG_SIZE = (1200, 630)
TOUCH_ICON = 180
FAVICON = 32

# Latin, Latin-1, punctuation, arrows and a few symbols the site uses.
UNICODES = "U+0020-007E,U+00A0-00FF,U+2010-2027,U+2030-203A,U+2190-2199,U+2122,U+2212,U+25A0-25FF,U+2605,U+2726"


def resize(img: Image.Image, width: int) -> Image.Image:
    """Resize an RGBA image premultiplied, so edges do not pick up dark fringes."""
    height = round(img.height * width / img.width)
    return img.convert("RGBa").resize((width, height), Image.LANCZOS).convert("RGBA")


def trimmed(img: Image.Image) -> Image.Image:
    """The crest cropped to its opaque pixels, centred on a square canvas."""
    art = img.crop(img.getchannel("A").getbbox())
    side = max(art.size)
    square = Image.new("RGBA", (side, side), (0, 0, 0, 0))
    square.alpha_composite(art, ((side - art.width) // 2, (side - art.height) // 2))
    return square


def radial(size: tuple[int, int], centre: tuple[float, float], radius: float, colour: tuple[int, int, int], strength: float) -> Image.Image:
    """An RGBA glow: colour fading out from centre to nothing at radius pixels."""
    layer = Image.new("L", size, 0)
    cx, cy, core = centre[0], centre[1], radius * 0.45
    ImageDraw.Draw(layer).ellipse((cx - core, cy - core, cx + core, cy + core), fill=round(255 * strength))
    layer = layer.filter(ImageFilter.GaussianBlur(radius * 0.4))
    glow = Image.new("RGBA", size, colour + (0,))
    glow.putalpha(layer)
    return glow


def wordmark_images() -> Image.Image:
    """Size the lettering for the masthead, hero and social preview."""
    art = Image.open(WORDMARK).convert("RGBA")
    # Ignore isolated, nearly transparent pixels when measuring the ink.
    bounds = art.getchannel("A").point(lambda a: 255 if a > 2 else 0).getbbox()
    word = art.crop(bounds)
    for width in (360, 800, 1600):
        resize(word, width).save(IMG / f"wordmark-{width}.webp", "WEBP", quality=94, method=6)
    return word


def crest_images(crest: Image.Image) -> None:
    for w in CREST_WEBP_WIDTHS:
        resize(crest, w).save(IMG / f"crest-{w}.webp", "WEBP", quality=WEBP_QUALITY, method=6)
    resize(crest, CREST_PNG_WIDTH).save(IMG / f"crest-{CREST_PNG_WIDTH}.png", optimize=True)

    # Icons use the crest without its transparent margin, so it fills the tab.
    tight = trimmed(crest)
    resize(tight, FAVICON).save(IMG / "favicon-32.png", optimize=True)
    # iOS draws transparency as black anyway; give it the site's dark field.
    touch = Image.new("RGBA", (TOUCH_ICON, TOUCH_ICON), VOID + (255,))
    touch.alpha_composite(radial(touch.size, (90, 90), 110, BLOOD, 0.9))
    inner = resize(tight, 150)
    touch.alpha_composite(inner, ((TOUCH_ICON - inner.width) // 2, (TOUCH_ICON - inner.height) // 2))
    touch.convert("RGB").save(IMG / "apple-touch-icon.png", optimize=True)


def og_image(crest: Image.Image, wordmark: Image.Image) -> None:
    """The link preview card: crest left with a gold rim light, wordmark right."""
    w, h = OG_SIZE
    card = Image.new("RGBA", OG_SIZE, VOID + (255,))
    card.alpha_composite(radial(OG_SIZE, (300, 315), 520, BLOOD, 1.0))
    card.alpha_composite(radial(OG_SIZE, (300, 300), 300, CRIMSON, 0.45))

    # A blade cut across the text column: a crimson wedge with a gold edge.
    col, col_w = 550, 604
    cut = Image.new("RGBA", OG_SIZE, (0, 0, 0, 0))
    d = ImageDraw.Draw(cut)
    d.polygon([(col, 446), (w, 356), (w, 410)], fill=CRIMSON + (235,))
    d.line([(col, 446), (w, 356)], fill=GOLD + (255,), width=3)
    card.alpha_composite(cut)

    art = resize(crest, 496)
    rim = Image.new("RGBA", art.size, GOLD + (0,))
    rim.putalpha(art.getchannel("A").filter(ImageFilter.GaussianBlur(16)).point(lambda v: round(v * 0.6)))
    pos = (32, (h - art.height) // 2)
    card.alpha_composite(rim, pos)
    card.alpha_composite(art, pos)

    d = ImageDraw.Draw(card)
    word = resize(wordmark, col_w)
    card.alpha_composite(word, (col, 210))
    label = ImageFont.truetype(str(FONTS / "Kanit-SemiBold.ttf"), 30)
    d.text((col + 6, 174), "DOOM  ·  CAPTURE THE FLAG", font=label, fill=GOLD_PALE, anchor="ls")
    d.text((col + 6, 516), "RED  ·  GOLD  ·  BLACK", font=label, fill=GOLD_PALE, anchor="ls")
    card.convert("RGB").save(IMG / "og.jpg", quality=88, optimize=True, progressive=True)


def tear_mask() -> None:
    """A band with both long edges torn like the crest's hood, for CSS mask-image.

    Fixed seed: rebuilding gives the same file. The viewBox is stretched to the
    element (preserveAspectRatio none), so the teeth stay short on any width.
    """
    rng = random.Random(1254)
    width, height, zone = 1200, 100, 22  # zone: depth of each torn edge

    def edge() -> list[tuple[float, float]]:
        """Points of one torn edge, y measured inward from the outer side."""
        pts, x = [], 0.0
        while x < width:
            # Mostly short ragged teeth; now and then a long tatter.
            long = rng.random() < 0.08
            tooth = zone * (rng.uniform(0.85, 1.0) if long else rng.uniform(0.15, 0.6))
            pts.append((x, zone - tooth))
            x += rng.uniform(5, 20)
        pts.append((width, zone * 0.5))
        return pts

    top = edge()
    bottom = [(x, height - y) for x, y in edge()][::-1]
    path = "M" + " L".join(f"{x:.1f} {y:.1f}" for x, y in top + bottom) + " Z"
    (IMG / "tear.svg").write_text(
        "<!-- static/img/tear.svg -->\n"
        "<!-- System: renegades-site -->\n"
        "<!-- Torn-cloth band mask (generated by tools/build_assets.py). -->\n"
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" preserveAspectRatio="none">'
        f'<path d="{path}" fill="#000"/></svg>\n'
    )


def web_fonts() -> None:
    for src, name in (("Kanit-BlackItalic.ttf", "kanit-black-italic.woff2"), ("Kanit-SemiBold.ttf", "kanit-semibold.woff2")):
        opts = subset.Options()
        opts.flavor = "woff2"
        opts.layout_features = ["*"]
        opts.name_IDs = ["*"]  # keep the copyright and licence records
        font = subset.load_font(str(FONTS / src), opts)
        sub = subset.Subsetter(opts)
        sub.populate(unicodes=subset.parse_unicodes(UNICODES))
        sub.subset(font)
        subset.save_font(font, str(WEBFONTS / name), opts)
    shutil.copyfile(FONTS / "OFL.txt", WEBFONTS / "OFL.txt")


def main() -> None:
    IMG.mkdir(parents=True, exist_ok=True)
    WEBFONTS.mkdir(parents=True, exist_ok=True)
    crest = Image.open(CREST).convert("RGBA")
    crest_images(crest)
    og_image(crest, wordmark_images())
    tear_mask()
    web_fonts()
    for p in sorted(list(IMG.iterdir()) + list(WEBFONTS.iterdir())):
        print(f"{p.relative_to(ROOT)}  {p.stat().st_size // 1024} KiB")


if __name__ == "__main__":
    main()
