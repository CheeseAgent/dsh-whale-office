"""Regenerate pet/door_anim.png (3-frame sliding-door atlas) for the v3.4 room.

Why: the v1.3.0 atlas was painted for the old office_bg.png door frame. After the
v3.4 modular room (pet/room_empty_base.png, 1344x756) replaced it, the blue
corridor panel no longer lined up with the new door frame and read as a floating
blue board. This script rebuilds frames 1/2 from the measured v3.4 door geometry
and reuses the soft floor-light layer from the original v1.3 atlas.

Run from the plugin root:
    python -X utf8 tools/make_door_anim.py

Outputs:
    pet/door_anim.png
    lib/assets/door_anim-7c61ee22b906.png
"""
from pathlib import Path

from PIL import Image
import numpy as np

ROOT = Path(__file__).resolve().parent.parent
SIZE = (240, 320)  # per-frame canvas, top-left placed at native (360,150)

# Measured v3.4 door opening on room_empty_base.png (global canvas px).
# The right leaf is a parallelogram spanning x 420..498; its top/bottom edges
# follow the isometric wall slope (-0.525 px y per px x).
LEAF_X0, LEAF_X1 = 420, 498
MID_X = 459  # frame 1 reveals the right half of the leaf (459..498)


def top(x: float) -> float:
    return 187.7 - 0.525 * (x - 440)


def bottom(x: float) -> float:
    return 351.0 - 0.525 * (x - 440)


def old_light_layer(old_atlas: np.ndarray, frame: int) -> np.ndarray:
    """Soft light pixels (alpha 4..199) of an original v1.3 frame."""
    fr = old_atlas[:, frame * 240:(frame + 1) * 240]
    a = fr[:, :, 3]
    m = (a > 3) & (a < 200)
    out = np.zeros_like(fr)
    out[m] = fr[m]
    return out


def paste_light(canvas: np.ndarray, light: np.ndarray, dx: int, dy: int) -> None:
    """Source-over composite of the soft light layer shifted by (dx, dy)."""
    h, w = canvas.shape[:2]
    ah, aw = light.shape[:2]
    for y in range(ah):
        ty = y + dy
        if ty < 0 or ty >= h:
            continue
        for x in range(aw):
            tx = x + dx
            if tx < 0 or tx >= w:
                continue
            _, _, _, a = light[y, x]
            if a <= 0:
                continue
            dst = canvas[ty, tx]
            da = dst[3]
            oa = a + da * (1 - a / 255.0)
            if oa <= 0:
                continue
            for c in range(3):
                dst[c] = (light[y, x, c] * a + dst[c] * da * (1 - a / 255.0)) / oa
            dst[3] = oa


def corridor_fill(canvas: np.ndarray, x0: int, x1: int) -> None:
    main = (67, 91, 115)
    strip = (96, 117, 136)
    for x in range(x0, x1 + 1):
        yt = int(round(top(x)))
        yb = int(round(bottom(x)))
        for y in range(yt, yb + 1):
            tx, ty = x - 360, y - 150
            if 0 <= tx < SIZE[0] and 0 <= ty < SIZE[1]:
                col = strip if y >= yb - 14 else main
                canvas[ty, tx] = (col[0], col[1], col[2], 255)


def main() -> None:
    old_atlas = np.array(
        Image.open(ROOT / "tools" / "door_anim_v13_source.png").convert("RGBA")
    ).astype(np.float32)

    f1 = np.zeros((320, 240, 4), dtype=np.float32)
    corridor_fill(f1, MID_X, LEAF_X1)
    paste_light(f1, old_light_layer(old_atlas, 1), -7, +1)

    f2 = np.zeros((320, 240, 4), dtype=np.float32)
    corridor_fill(f2, LEAF_X0, LEAF_X1)
    paste_light(f2, old_light_layer(old_atlas, 2), -18, +5)

    atlas = np.zeros((320, 720, 4), dtype=np.uint8)
    atlas[:, 240:480] = np.clip(f1, 0, 255).astype(np.uint8)
    atlas[:, 480:720] = np.clip(f2, 0, 255).astype(np.uint8)
    img = Image.fromarray(atlas, "RGBA")
    img.save(ROOT / "pet" / "door_anim.png")
    img.save(ROOT / "lib" / "assets" / "door_anim-7c61ee22b906.png")
    print("wrote pet/door_anim.png and lib/assets/door_anim-7c61ee22b906.png")


if __name__ == "__main__":
    main()
