#!/usr/bin/env python3
"""从 build/icons/appicon.svg 的几何，生成各端使用的图标。

产出：
  - build/icons/appicon-fullbleed.png   满幅方图（给圆角脚本 / maskable）
  - build/icons/appicon-rounded.png     圆角透明副本
  - build/appicon.png                   Wails 源图标（macOS/Windows）
  - build/windows/icon.ico
  - mcp/webstatic/dist/icon-180.png
  - mcp/webstatic/dist/icon-192.png
  - mcp/webstatic/dist/icon-512.png
  - mcp/webstatic/dist/icon-maskable-192.png
  - mcp/webstatic/dist/icon-maskable-512.png

用法（仓库根目录）：
  python3.13 scripts/gen-icons-from-svg.py
"""
from __future__ import annotations

from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
SVG_SIZE = 1024
BG = (0x1A, 0x22, 0x2D, 255)
WHITE = (255, 255, 255, 255)
TEAL = (0x41, 0xA1, 0x9D, 255)


def render_square_fullbleed(size: int = SVG_SIZE) -> Image.Image:
    """按 appicon.svg 路径画满幅不透明方图。"""
    scale = size / SVG_SIZE
    img = Image.new("RGBA", (size, size), BG)
    draw = ImageDraw.Draw(img)

    def s(v: float) -> float:
        return v * scale

    # T
    draw.polygon(
        [
            (s(237), s(264)),
            (s(573), s(264)),
            (s(573), s(332)),
            (s(439), s(332)),
            (s(439), s(694)),
            (s(364), s(694)),
            (s(364), s(332)),
            (s(237), s(332)),
        ],
        fill=WHITE,
    )
    # N：左右竖笔 + 斜笔
    draw.rectangle([s(475), s(366), s(550), s(694)], fill=WHITE)
    draw.rectangle([s(713), s(366), s(788), s(694)], fill=WHITE)
    draw.polygon(
        [(s(550), s(366)), (s(788), s(694)), (s(713), s(694)), (s(475), s(366))],
        fill=WHITE,
    )
    # 青色下划线
    draw.rounded_rectangle(
        [s(332), s(766), s(332 + 363), s(766 + 13)],
        radius=max(1, int(round(s(6.5)))),
        fill=TEAL,
    )
    return img


def squircle_mask(size: int, radius_ratio: float = 0.2237) -> Image.Image:
    """macOS 连续圆角遮罩（与 scripts/round-appicon.go 一致）。"""
    radius = size * radius_ratio
    mask = Image.new("L", (size, size), 0)
    px = mask.load()
    samples = 4
    step = 1.0 / samples
    n = 5.0

    def inside(x: float, y: float) -> bool:
        if x < 0 or y < 0 or x >= size or y >= size:
            return False
        if radius <= x < size - radius or radius <= y < size - radius:
            return True
        cx, cy = x, y
        if x < radius and y < radius:
            cx, cy = radius, radius
        elif x >= size - radius and y < radius:
            cx, cy = size - radius, radius
        elif x < radius and y >= size - radius:
            cx, cy = radius, size - radius
        elif x >= size - radius and y >= size - radius:
            cx, cy = size - radius, size - radius
        else:
            return True
        dx = abs(x - cx) / radius
        dy = abs(y - cy) / radius
        return dx**n + dy**n <= 1.0

    for y in range(size):
        for x in range(size):
            acc = 0.0
            for sy in range(samples):
                for sx in range(samples):
                    if inside(x + (sx + 0.5) * step, y + (sy + 0.5) * step):
                        acc += 1.0
            px[x, y] = int(acc / (samples * samples) * 255 + 0.5)
    return mask


def apply_squircle(art: Image.Image) -> Image.Image:
    out = art.copy()
    out.putalpha(squircle_mask(art.size[0]))
    return out


def make_maskable(square: Image.Image, size: int, content_ratio: float = 0.68) -> Image.Image:
    """安全区缩放：重要内容落在中心约 68%。"""
    out = Image.new("RGBA", (size, size), BG)
    content = int(round(size * content_ratio))
    logo = square.resize((content, content), Image.Resampling.LANCZOS)
    off = (size - content) // 2
    out.paste(logo, (off, off))
    return out


def save_png(img: Image.Image, path: Path) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    img.save(path, format="PNG", optimize=True)
    print(f"ok {path.relative_to(ROOT)} ({img.size[0]}x{img.size[1]})")


def main() -> None:
    icons_dir = ROOT / "build" / "icons"
    web_dir = ROOT / "mcp" / "webstatic" / "dist"

    square = render_square_fullbleed(1024)
    save_png(square, icons_dir / "appicon-fullbleed.png")

    rounded = apply_squircle(square)
    save_png(rounded, ROOT / "build" / "appicon.png")
    save_png(rounded, icons_dir / "appicon-rounded.png")

    for sz, name in ((180, "icon-180.png"), (192, "icon-192.png"), (512, "icon-512.png")):
        save_png(rounded.resize((sz, sz), Image.Resampling.LANCZOS), web_dir / name)

    for sz in (192, 512):
        save_png(make_maskable(square, sz), web_dir / f"icon-maskable-{sz}.png")

    ico_sizes = [(256, 256), (128, 128), (64, 64), (48, 48), (32, 32), (16, 16)]
    ico_images = [rounded.resize(s, Image.Resampling.LANCZOS) for s in ico_sizes]
    ico_path = ROOT / "build" / "windows" / "icon.ico"
    ico_images[0].save(ico_path, format="ICO", sizes=ico_sizes, append_images=ico_images[1:])
    print(f"ok {ico_path.relative_to(ROOT)} sizes={ico_sizes}")


if __name__ == "__main__":
    main()
