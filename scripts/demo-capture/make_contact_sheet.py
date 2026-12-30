#!/usr/bin/env python3
"""Assemble the 2x2 contact sheet from the four ordered demo frames.
Usage: make_contact_sheet.py <demo-artifacts-dir>"""
import json
import os
import sys

from PIL import Image

DEFAULT_FRAMES = ["01-landing.png", "02-case-needs-approval.png",
                  "03-approval-card.png", "04-final-stop-unsent.png"]
W, H = 800, 500


def main() -> int:
    out_dir = sys.argv[1]
    frames = DEFAULT_FRAMES
    frames_file = os.path.join(out_dir, ".frames.json")
    if os.path.exists(frames_file):
        with open(frames_file) as f:
            frames = json.load(f)["frames"]
    cols = 2
    rows = (len(frames) + cols - 1) // cols
    sheet = Image.new("RGB", (W * cols, H * rows), "white")
    for i, name in enumerate(frames):
        path = os.path.join(out_dir, name)
        im = Image.open(path).convert("RGB")
        im.thumbnail((W, H))
        cell = Image.new("RGB", (W, H), "white")
        cell.paste(im, ((W - im.width) // 2, (H - im.height) // 2))
        sheet.paste(cell, ((i % 2) * W, (i // 2) * H))
    dest = os.path.join(out_dir, "contact-sheet.png")
    sheet.save(dest)
    print(f"contact-sheet written: {dest} {sheet.width}x{sheet.height}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
