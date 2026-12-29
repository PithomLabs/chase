#!/usr/bin/env python3
"""Assemble the 2x2 contact sheet from the four ordered demo frames.
Usage: make_contact_sheet.py <demo-artifacts-dir>"""
import os
import sys

from PIL import Image

FRAMES = ["01-landing.png", "02-case-needs-approval.png",
          "03-approval-card.png", "04-final-stop-unsent.png"]
W, H = 800, 500


def main() -> int:
    out_dir = sys.argv[1]
    sheet = Image.new("RGB", (W * 2, H * 2), "white")
    for i, name in enumerate(FRAMES):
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
