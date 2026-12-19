#!/usr/bin/env python3
"""Turn an ANSI frame from themeshots into a PNG, one terminal cell per grid
cell, so the picture lines up exactly like a terminal would draw it.

    python3 tools/themeshots/render.py FRAME.ansi OUT.png BG [FONT_DIR]

Needs Pillow and the DejaVu Sans Mono fonts (Regular, Bold, Oblique,
BoldOblique); FONT_DIR defaults to /usr/share/fonts/truetype/dejavu.
"""
import re
import sys
import unicodedata

from PIL import Image, ImageDraw, ImageFont

SIZE = 22          # font size in pixels
LINE = 1.3         # line height as a multiple of SIZE
PAD = 24           # padding around the terminal, in pixels
DEFAULT_FG = (215, 218, 224)

BASIC = [
    (0, 0, 0), (205, 49, 49), (13, 188, 121), (229, 229, 16),
    (36, 114, 200), (188, 63, 188), (17, 168, 205), (229, 229, 229),
    (102, 102, 102), (241, 76, 76), (35, 209, 139), (245, 245, 67),
    (59, 142, 234), (214, 112, 214), (41, 184, 219), (255, 255, 255),
]


def xterm256(n):
    if n < 16:
        return BASIC[n]
    if n < 232:
        n -= 16
        steps = [0, 95, 135, 175, 215, 255]
        return (steps[n // 36], steps[(n // 6) % 6], steps[n % 6])
    v = 8 + (n - 232) * 10
    return (v, v, v)


def hexrgb(s):
    s = s.lstrip("#")
    return tuple(int(s[i:i + 2], 16) for i in (0, 2, 4))


def blend(a, b, f):
    return tuple(round(x + (y - x) * f) for x, y in zip(a, b))


class Pen:
    def __init__(self):
        self.reset()

    def reset(self):
        self.fg = None
        self.bg = None
        self.bold = self.italic = self.under = self.faint = self.inverse = self.strike = False

    def sgr(self, params):
        p = [int(x) if x else 0 for x in params.split(";")] if params else [0]
        i = 0
        while i < len(p):
            c = p[i]
            if c == 0:
                self.reset()
            elif c == 1:
                self.bold = True
            elif c == 2:
                self.faint = True
            elif c == 3:
                self.italic = True
            elif c == 4:
                self.under = True
            elif c == 7:
                self.inverse = True
            elif c == 9:
                self.strike = True
            elif c == 22:
                self.bold = self.faint = False
            elif c == 23:
                self.italic = False
            elif c == 24:
                self.under = False
            elif c == 27:
                self.inverse = False
            elif c == 29:
                self.strike = False
            elif c in (38, 48):
                if i + 1 < len(p) and p[i + 1] == 2 and i + 4 < len(p):
                    col = tuple(p[i + 2:i + 5])
                    i += 4
                elif i + 1 < len(p) and p[i + 1] == 5 and i + 2 < len(p):
                    col = xterm256(p[i + 2])
                    i += 2
                else:
                    col = None
                if c == 38:
                    self.fg = col
                else:
                    self.bg = col
            elif c == 39:
                self.fg = None
            elif c == 49:
                self.bg = None
            elif 30 <= c <= 37:
                self.fg = BASIC[c - 30]
            elif 40 <= c <= 47:
                self.bg = BASIC[c - 40]
            elif 90 <= c <= 97:
                self.fg = BASIC[c - 90 + 8]
            elif 100 <= c <= 107:
                self.bg = BASIC[c - 100 + 8]
            i += 1


TOKEN = re.compile(r"\x1b\[([0-9;]*)([A-Za-z])|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|(.)", re.S)


def parse(text):
    """Returns rows of cells: (char, fg, bg, bold, italic, under, strike, faint)."""
    pen = Pen()
    rows, row = [], []
    for m in TOKEN.finditer(text):
        if m.group(2):
            if m.group(2) == "m":
                pen.sgr(m.group(1))
            continue
        ch = m.group(3)
        if ch is None:
            continue
        if ch == "\n":
            rows.append(row)
            row = []
            continue
        if ch == "\r" or unicodedata.combining(ch):
            continue
        fg, bg = pen.fg, pen.bg
        if pen.inverse:
            fg, bg = bg, fg
        cell = (ch, fg, bg, pen.bold, pen.italic, pen.under, pen.strike, pen.faint)
        row.append(cell)
        if unicodedata.east_asian_width(ch) in ("W", "F"):
            row.append(None)  # second half of a wide character
    if row:
        rows.append(row)
    while rows and not rows[-1]:
        rows.pop()
    return rows


def main():
    src, out, bg = sys.argv[1], sys.argv[2], hexrgb(sys.argv[3])
    fdir = sys.argv[4] if len(sys.argv) > 4 else "/usr/share/fonts/truetype/dejavu"
    fonts = {
        (False, False): ImageFont.truetype(f"{fdir}/DejaVuSansMono.ttf", SIZE),
        (True, False): ImageFont.truetype(f"{fdir}/DejaVuSansMono-Bold.ttf", SIZE),
        (False, True): ImageFont.truetype(f"{fdir}/DejaVuSansMono-Oblique.ttf", SIZE),
        (True, True): ImageFont.truetype(f"{fdir}/DejaVuSansMono-BoldOblique.ttf", SIZE),
    }
    cw = round(fonts[(False, False)].getlength("M"))
    ch = round(SIZE * LINE)
    with open(src, encoding="utf-8") as f:
        rows = parse(f.read())
    cols = max(len(r) for r in rows)
    img = Image.new("RGB", (cols * cw + 2 * PAD, len(rows) * ch + 2 * PAD), bg)
    d = ImageDraw.Draw(img)
    ascent = fonts[(False, False)].getmetrics()[0]
    base = (ch - SIZE) // 2
    for y, row in enumerate(rows):
        for x, cell in enumerate(row):
            if cell is None:
                continue
            c, fg, cbg, bold, italic, under, strike, faint = cell
            fg = fg or DEFAULT_FG
            cbg = cbg or bg
            if faint:
                fg = blend(fg, cbg, 0.45)
            px, py = PAD + x * cw, PAD + y * ch
            w = cw * (2 if x + 1 < len(row) and row[x + 1] is None else 1)
            if cbg != bg:
                d.rectangle([px, py, px + w - 1, py + ch - 1], fill=cbg)
            if c == " ":
                continue
            o = ord(c)
            if 0x2500 <= o <= 0x257F:
                box(d, c, px, py, cw, ch, fg)
            else:
                d.text((px, py + base), c, font=fonts[(bold, italic)], fill=fg)
            if under:
                d.line([px, py + base + ascent + 2, px + w - 1, py + base + ascent + 2], fill=fg)
            if strike:
                d.line([px, py + ch // 2, px + w - 1, py + ch // 2], fill=fg)
    img.save(out)


# Box-drawing characters are drawn as lines, so they join across cells the way
# a terminal draws them (font glyphs leave gaps with a tall line height).
LINES = {
    "─": "lr", "━": "lr", "│": "ud", "┃": "ud", "┌": "rd", "┐": "ld", "└": "ru", "┘": "lu",
    "├": "udr", "┤": "udl", "┬": "lrd", "┴": "lru", "┼": "lrud",
    "╭": "rd", "╮": "ld", "╰": "ru", "╯": "lu",
}


def box(d, c, px, py, cw, ch, fg):
    parts = LINES.get(c)
    if parts is None:
        return
    cx, cy = px + cw // 2, py + ch // 2
    t = 2 if c in "━┃" else 1
    if "l" in parts:
        d.line([px, cy, cx, cy], fill=fg, width=t)
    if "r" in parts:
        d.line([cx, cy, px + cw, cy], fill=fg, width=t)
    if "u" in parts:
        d.line([cx, py, cx, cy], fill=fg, width=t)
    if "d" in parts:
        d.line([cx, cy, cx, py + ch], fill=fg, width=t)


if __name__ == "__main__":
    main()
