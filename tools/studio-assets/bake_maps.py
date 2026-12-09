"""Bake original master and web color maps.

Run with Python, Pillow and numpy before launching the Blender build.
"""
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFont

HERE = Path(__file__).resolve().parent
PROJECT = HERE.parents[1]
OUT = HERE / 'sources'
SIZE = 4096
FONT = PROJECT / 'web/src/fonts/ibm-plex-mono.ttf'
LETTERS = 'ШТРИХ·ПАРА· '


def correlated_noise(rng, size, steps_x, steps_y):
    samples = rng.integers(0, 256, (steps_y, steps_x), dtype=np.uint8)
    scaled = Image.fromarray(samples).resize((size, size), Image.Resampling.BICUBIC)
    return (np.asarray(scaled, dtype=np.float32) - 128) / 128


def save(image, name, web_size):
    image.save(OUT / f'{name}-master.jpg', quality=94, subsampling=0)
    image.resize((web_size, web_size), Image.Resampling.LANCZOS).save(
        OUT / f'{name}.jpg', quality=90, subsampling=0,
    )


def stock():
    rng = np.random.default_rng(42)
    noise = correlated_noise(rng, SIZE, 106, 92) * 2.8
    noise += correlated_noise(rng, SIZE, 732, 460) * 2.2
    noise += rng.normal(0, 1.24, (SIZE, SIZE)).astype(np.float32)
    rgb = np.clip(np.array([226, 205, 157]) + noise[..., None], 0, 255).astype(np.uint8)
    image = Image.fromarray(rgb)
    draw = ImageDraw.Draw(image)
    font = ImageFont.truetype(FONT, 1160)
    for i, glyph in enumerate(LETTERS):
        left, top = i % 4 * (SIZE // 4), i // 4 * 1344
        c_x, c_y = left + SIZE // 8, top + 672
        box = draw.textbbox((0,0), glyph, font=font, stroke_width=3)
        p_x, p_y = c_x - (box[0] + box[2])/2, c_y - (box[1] + box[3])/2
        if glyph == '·':
            p_y += 16
        draw.text((p_x,p_y), glyph, font=font, fill=(34, 39, 31), stroke_width=3)
    save(image, 'paper-atlas', 1024)


def larch():
    rng = np.random.default_rng(102)
    warp = correlated_noise(rng, SIZE, 8, 11)
    grain_x = np.arange(SIZE, dtype=np.float32)[None, :]
    fine = correlated_noise(rng, SIZE, 720, 59)
    soft = correlated_noise(rng, SIZE, 184, 12)
    stain = correlated_noise(rng, SIZE, 21, 10)
    band_1 = np.cos((grain_x + warp * 28) * .057)
    band_2 = np.cos((grain_x + warp * 14 + soft * 5) * .181)
    grain = band_1 * 4.5 + band_2 * 1.1 + fine * 6 + soft * 9 + stain * 9
    grain += rng.normal(0, .8, (SIZE, SIZE)).astype(np.float32)
    rgb = np.clip(np.array([182, 128, 77]) + grain[..., None], 0, 255).astype(np.uint8)
    save(Image.fromarray(rgb), 'larch-diffuse', 1024)


if __name__ == '__main__':
    OUT.mkdir(exist_ok=True)
    stock()
    larch()
