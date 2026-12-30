#!/usr/bin/env python3
"""Prompt26 judge-ready assembly (demo-only tooling).

Builds primary.webm (75-100s target) and appendix.webm (~15s) from the
genuine raw capture in demo-artifacts-judge-ready/raw/, using system
ffmpeg. Captions live in a dedicated bottom band (video scaled/padded
above it) so no application content is ever covered. Freeze-holds are
frames genuinely captured in the same session (milestone screenshots);
the idle click-wait is trimmed around one continuous approach+click
segment. An editorial ring highlights the Start review button during
the click segment: the OS pointer itself is not captured by Playwright
screencast (verified) nor by x11grab on this session (verified with a
center-hold test) — disclosed in INDEX.md.
"""
import json
import subprocess
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[2]
PKG = ROOT / "demo-artifacts-judge-ready"
RAW = PKG / "raw"
WORK = PKG / "assemble-work"
WORK.mkdir(exist_ok=True)

W, H = 1920, 1080
VW, VH, BAND = 1920, 960, 120
FONT_BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
FONT_REG = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
BG = (11, 18, 32)


def font(size):
    return ImageFont.truetype(FONT_BOLD, size)


def band_png(name, lines):
    """lines: list of (text, size, color)."""
    img = Image.new("RGB", (W, BAND), BG)
    d = ImageDraw.Draw(img)
    total = sum(s + 14 for _, s, _ in lines) - 14
    y = (BAND - total) // 2
    for text, size, color in lines:
        f = font(size)
        box = d.textbbox((0, 0), text, font=f)
        d.text(((W - (box[2] - box[0])) // 2, y), text, font=f, fill=color)
        y += size + 14
    p = WORK / name
    img.save(p)
    return p


def card_png(name, lines):
    """Full-frame title card. lines: list of (text, size, color, gap_after)."""
    img = Image.new("RGB", (W, H), BG)
    d = ImageDraw.Draw(img)
    total = sum(s + g for _, s, _, g in lines)
    y = (H - total) // 2
    for text, size, color, gap in lines:
        f = font(size)
        box = d.textbbox((0, 0), text, font=f)
        d.text(((W - (box[2] - box[0])) // 2, y), text, font=f, fill=color)
        y += size + gap
    p = WORK / name
    img.save(p)
    return p


def run(cmd):
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        print("FAILED:", " ".join(cmd), "\n", r.stderr[-2000:], file=sys.stderr)
        raise SystemExit(1)
    return r


def raw_segment(name, start, dur, band, ring=False):
    vf = "scale=1707:960,pad=1920:960:(ow-iw)/2:0:color=0x0B1220"
    if ring:
        vf += ",drawbox=x=545:y=812:w=140:h=62:color=0xFACC15:t=6"
    out = WORK / name
    run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
         "-ss", str(start), "-t", str(dur), "-i", str(RAW / "demo-walkthrough-final.webm"),
         "-loop", "1", "-t", str(dur), "-i", str(band),
         "-filter_complex", f"[0:v]{vf}[v];[1:v]scale=1920:120[b];[v][b]vstack=inputs=2",
         "-c:v", "libvpx-vp9", "-b:v", "2200k", "-speed", "4", "-pix_fmt", "yuv420p", str(out)])
    return out


def freeze_segment(name, png, dur, band):
    out = WORK / name
    run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
         "-loop", "1", "-t", str(dur), "-i", str(png),
         "-loop", "1", "-t", str(dur), "-i", str(band),
         "-filter_complex", "[0:v]scale=1707:960,pad=1920:960:(ow-iw)/2:0:color=0x0B1220[v];[1:v]scale=1920:120[b];[v][b]vstack=inputs=2",
         "-c:v", "libvpx-vp9", "-b:v", "1200k", "-speed", "4", "-pix_fmt", "yuv420p", "-r", "25", str(out)])
    return out


def concat(parts, out_path):
    # All segments share codec/size/fps, so the concat demuxer + stream
    # copy joins losslessly (the concat filter cannot streamcopy).
    lst = WORK / f"concat-{out_path.stem}.txt"
    lst.write_text("".join(f"file '{p.resolve()}'\n" for p in parts))
    run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
         "-f", "concat", "-safe", "0", "-i", str(lst),
         "-c", "copy", str(out_path)])


def still_video(name, png, dur):
    out = WORK / name
    run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
         "-loop", "1", "-t", str(dur), "-i", str(png),
         "-c:v", "libvpx-vp9", "-b:v", "1200k", "-speed", "4", "-pix_fmt", "yuv420p", "-r", "25", str(out)])
    return out


def main():
    white = (255, 255, 255)
    soft = (203, 213, 225)
    yellow = (250, 204, 21)
    gray = (148, 163, 184)

    title = card_png("title.png", [
        ("CHASE — Evidence-backed accounts receivable", 64, white, 28),
        ("Know what is owed. Verify the evidence. Respond with confidence.", 40, soft, 0),
    ])
    band_case = band_png("band-case.png", [("Acme Studio · INV-001 · USD 6,000 · Unpaid / Disputed", 46, white)])
    band_click = band_png("band-click.png", [("One review. Evidence before action.", 48, white)])
    band_pine = band_png("band-pine.png", [("Pinecone finds candidates. It does not establish truth.", 44, white)])
    band_box = band_png("band-box.png", [("Box verifies the source documents before CHASE relies on them.", 42, white)])
    band_claim = band_png("band-claim.png", [
        ("The client says it was paid. That is a claim — not proof of payment.", 42, white),
        ("Invoice status: UNPAID / DISPUTED", 38, yellow),
    ])
    band_grounded = band_png("band-grounded.png", [("A response grounded in verified evidence — not assumptions.", 44, white)])
    band_prepared = band_png("band-prepared.png", [
        ("Prepared — awaiting owner review. Customer delivery unavailable in v0.1.0.", 42, white),
        ("LOCAL build — local provider doubles, not live providers", 30, gray),
    ])

    # Raw timeline (verified by frame sampling): top opening ~1.2-3.8s,
    # script scroll ~3.8-6.5s, idle wait trimmed, approach+click
    # continuous 24.0-30.5s (click ~29.1s), run to ~39s, claim scroll
    # ~39-45.5s, evidence/proposal ~45.5-51s, prepared ~51-58.2s.
    parts = []
    durations = []
    def add(seg, dur, group):
        parts.append(seg)
        durations.append({"file": seg.name, "duration": dur, "group": group})

    add(still_video("s-title.webm", title, 3.0), 3.0, "G1")
    add(raw_segment("s-open.webm", 1.2, 2.6, band_case), 2.6, "G1")
    add(freeze_segment("s-open-freeze.webm", RAW / "01-opening.png", 6.0, band_case), 6.0, "G1")
    add(raw_segment("s-scroll.webm", 3.8, 2.7, band_click), 2.7, "G2")
    add(raw_segment("s-click.webm", 24.0, 6.5, band_click, ring=True), 6.5, "G2")
    add(raw_segment("s-progress.webm", 30.5, 8.5, band_pine), 8.5, "G3")
    add(freeze_segment("s-searching-freeze.webm", RAW / "progress-06.png", 3.0, band_pine), 3.0, "G3")
    add(freeze_segment("s-verifying-freeze.webm", RAW / "progress-07.png", 6.0, band_box), 6.0, "G3")
    add(raw_segment("s-claim.webm", 39.0, 6.5, band_claim), 6.5, "G4")
    add(freeze_segment("s-claim-freeze.webm", RAW / "03-adversarial-claim.png", 6.0, band_claim), 6.0, "G4")
    add(raw_segment("s-evidence.webm", 45.5, 5.5, band_grounded), 5.5, "G5")
    add(freeze_segment("s-evidence-freeze.webm", RAW / "04-evidence-verified.png", 4.0, band_grounded), 4.0, "G5")
    add(freeze_segment("s-proposal-freeze.webm", RAW / "05-proposal.png", 2.5, band_grounded), 2.5, "G5")
    add(raw_segment("s-prepared.webm", 51.0, 7.2, band_prepared), 7.2, "G6")
    add(freeze_segment("s-prepared-freeze.webm", RAW / "06-final-prepared.png", 6.0, band_prepared), 6.0, "G6")

    total = sum(d["duration"] for d in durations)
    print(f"primary total (pre-mux): {total:.1f}s")
    concat(parts, PKG / "primary-silent.webm")
    (PKG / "segments.json").write_text(json.dumps(durations, indent=2))

    # Appendix ~15s: title card + panel video (band layout) + panel freeze.
    app_title = card_png("app-title.png", [
        ("Adversarial benchmark — Missing governing agreement", 56, white, 30),
        ("BENCHMARK — not the primary live-local workflow", 42, yellow, 0),
    ])
    band_abstain = band_png("band-abstain.png", [("When governing evidence is missing, CHASE abstains.", 46, white)])
    app_parts = [
        still_video("a-title.webm", app_title, 3.0),
        freeze_segment("a-panel.webm", RAW / "08-appendix-benchmark.png", 9.0, band_abstain),
        freeze_segment("a-panel-freeze.webm", RAW / "08-appendix-benchmark.png", 3.0, band_abstain),
    ]
    concat(app_parts, PKG / "appendix.webm")
    print("appendix assembled (15s nominal)")

    # Contact sheet (jpg): segment-midpoint frames of the silent primary
    # plus one appendix frame, sampled from the assembled files.
    probe_times = []
    acc = 0.0
    for d in durations:
        probe_times.append(acc + d["duration"] / 2)
        acc += d["duration"]
    thumbs = []
    for i, t in enumerate(probe_times):
        p = WORK / f"ct-{i:02d}.png"
        run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
             "-i", str(PKG / "primary-silent.webm"), "-ss", str(t), "-frames:v", "1",
             "-vf", "scale=480:270", str(p)])
        thumbs.append(p)
    p = WORK / "ct-app.png"
    run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
         "-i", str(PKG / "appendix.webm"), "-ss", "7", "-frames:v", "1",
         "-vf", "scale=480:270", str(p)])
    thumbs.append(p)
    cols = 4
    rows = (len(thumbs) + cols - 1) // cols
    sheet = Image.new("RGB", (480 * cols, 270 * rows), "white")
    for i, p in enumerate(thumbs):
        sheet.paste(Image.open(p), ((i % cols) * 480, (i // cols) * 270))
    sheet.save(PKG / "contact-sheet.jpg", quality=88)
    print("contact-sheet.jpg written")


if __name__ == "__main__":
    main()
