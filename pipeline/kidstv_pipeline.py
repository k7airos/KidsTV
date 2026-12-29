#!/usr/bin/env python3
"""
KidsTV Curriculum Remastering Pipeline CLI (v0.1)

Reusable, idempotent CLI to build non-destructive `.lesson/` sidecar packages
from locally owned kids English videos, flashcards, and picture-book PDFs:
  1. Edge-transition cut-point detection (ffmpeg raw RGB24 pipe + 0.5s refinement)
  2. PDF picture-book page splitting to WebP (PyMuPDF / pdftoppm / macOS PDFKit)
  3. Flashcard matching & WebP transcoding (with clean SVG fallback)
  4. Spoken English TTS synthesis normalized to -16 LUFS via ffmpeg loudnorm
  5. Strict manifest.json v1 assembly + `.ignore` sentinel + automated QA gate
"""

import argparse
import glob
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple


SCHEMA_VERSION = 1


def run_cmd(cmd: List[str], check: bool = True) -> subprocess.CompletedProcess:
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=check)


def probe_duration(video_path: str) -> float:
    res = run_cmd([
        "ffprobe", "-v", "error",
        "-show_entries", "format=duration",
        "-of", "default=nw=1:nk=1",
        video_path,
    ])
    return float(res.stdout.decode("utf-8").strip())


def sample_edge_metrics(
    video_path: str,
    interval: float = 2.0,
    start_sec: float = 0.0,
    duration_sec: Optional[float] = None,
) -> List[Tuple[float, float, float]]:
    """
    Sample frames via a single ffmpeg rawvideo pipe and return
    [(timestamp_sec, edge_lum, edge_sat), ...].
    """
    w, h = 160, 90
    cmd = ["ffmpeg", "-v", "error"]
    if start_sec > 0:
        cmd += ["-ss", f"{start_sec:.2f}"]
    cmd += ["-i", video_path]
    if duration_sec is not None and duration_sec > 0:
        cmd += ["-t", f"{duration_sec:.2f}"]
    fps = 1.0 / max(interval, 0.25)
    cmd += ["-vf", f"fps={fps:.4f},scale={w}:{h}", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"]

    res = run_cmd(cmd)
    raw = res.stdout
    frame_bytes = w * h * 3
    count = len(raw) // frame_bytes
    metrics: List[Tuple[float, float, float]] = []

    xs = list(range(2, 16, 2)) + list(range(w - 16, w - 2, 2))
    ys = list(range(10, h - 10, 4))
    total = len(xs) * len(ys)

    for i in range(count):
        t = start_sec + i * interval
        base = i * frame_bytes
        lum_sum = 0.0
        sat_sum = 0.0
        for y in ys:
            row_off = base + y * w * 3
            for x in xs:
                idx = row_off + x * 3
                r, g, b = raw[idx], raw[idx + 1], raw[idx + 2]
                mx = r if r >= g and r >= b else (g if g >= b else b)
                mn = r if r <= g and r <= b else (g if g <= b else b)
                lum_sum += (r + g + b) / 3.0
                sat_sum += (mx - mn)
        metrics.append((t, lum_sum / total, sat_sum / total))
    return metrics


def detect_cut_point(
    video_path: str,
    interval: float = 2.0,
    min_sec: float = 0.0,
    sustain_sec: float = 6.0,
    save_qa_dir: Optional[str] = None,
) -> Dict[str, Any]:
    """
    Detect where landscape animation transitions into a light/neutral
    interactive UI screen, then refine at 0.5s precision.
    """
    duration = probe_duration(video_path)
    effective_min = min_sec if min_sec > 0 else max(120.0, duration * 0.35)
    coarse = sample_edge_metrics(video_path, interval=interval)
    needed_frames = max(3, int(round(sustain_sec / interval)))

    def is_interactive_frame(lum: float, sat: float) -> bool:
        return lum >= 150.0 and sat <= 35.0

    # Find the earliest sustained run of interactive frames after effective_min
    coarse_cut: Optional[float] = None
    for i, (t, lum, sat) in enumerate(coarse):
        if t < effective_min:
            continue
        if not is_interactive_frame(lum, sat):
            continue
        window = coarse[i : i + needed_frames]
        if len(window) < needed_frames:
            continue
        hits = sum(1 for _, wl, ws in window if is_interactive_frame(wl, ws))
        if hits >= int(needed_frames * 0.8):
            prev = coarse[max(0, i - 3) : i]
            if prev and all(pl < 110.0 for _, pl, _ in prev):
                coarse_cut = t
                break

    detected = coarse_cut is not None
    refined_cut: float
    method: str
    if coarse_cut is not None:
        win_start = max(0.0, coarse_cut - 6.0)
        fine = sample_edge_metrics(video_path, interval=0.5, start_sec=win_start, duration_sec=10.0)
        refined_cut = coarse_cut
        for idx in range(1, len(fine)):
            t_prev, l_prev, _ = fine[idx - 1]
            t_cur, l_cur, s_cur = fine[idx]
            if l_prev < 115.0 and is_interactive_frame(l_cur, s_cur):
                refined_cut = max(0.0, round(t_cur - 0.5, 1))
                break
        method = "edge_luminance_transition"
    else:
        refined_cut = round(duration * 0.85, 1)
        method = "fallback_ratio_0.85"

    qa_frames: Dict[str, str] = {}
    if save_qa_dir:
        os.makedirs(save_qa_dir, exist_ok=True)
        stem = Path(video_path).stem
        for tag, ts in [("before", max(0.0, refined_cut - 2.0)), ("after", min(duration - 0.5, refined_cut + 2.0))]:
            out_img = os.path.join(save_qa_dir, f"{stem}_cut_{tag}.jpg")
            run_cmd([
                "ffmpeg", "-y", "-v", "error",
                "-ss", f"{ts:.2f}", "-i", video_path,
                "-frames:v", "1", "-q:v", "4", out_img,
            ])
            qa_frames[tag] = out_img

    return {
        "video": os.path.basename(video_path),
        "duration_sec": round(duration, 2),
        "video_cut_sec": round(refined_cut, 2),
        "detected": detected,
        "method": method,
        "qa_frames": qa_frames,
    }


def probe_video_dimensions(video_path: str) -> Tuple[int, int]:
    res = run_cmd([
        "ffprobe", "-v", "error",
        "-select_streams", "v:0",
        "-show_entries", "stream=width,height",
        "-of", "csv=p=0:s=x",
        video_path,
    ])
    line = res.stdout.decode("utf-8").strip().splitlines()[0]
    w_str, h_str = line.split("x", 1)
    return int(w_str), int(h_str)


def parse_crop_ratio(value: Optional[str]) -> Optional[float]:
    if value is None:
        return None
    s = str(value).strip().lower()
    if s in ("", "auto", "none"):
        return None
    ratio = float(s)
    if ratio < 0.0 or ratio >= 0.35:
        raise ValueError(f"crop ratio must be in [0.0, 0.35), got {ratio}")
    return ratio


def detect_bottom_watermark_crop(img_path: str) -> float:
    """
    Detect a white-margin bottom scanner watermark (e.g. CamScanner footer strip)
    in the bottom ~8% of a scanned PDF page and return a safe crop ratio (e.g. 0.06).
    Returns 0.0 for clean borderless pages so genuine content is never clipped.
    """
    w, h = 160, 200
    res = run_cmd([
        "ffmpeg", "-v", "error",
        "-i", img_path,
        "-vf", f"scale={w}:{h}",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-",
    ])
    raw = res.stdout
    if len(raw) < w * h * 3:
        return 0.0

    half_w = w // 2

    def row_non_white(y: int) -> Tuple[int, int]:
        off = y * w * 3
        left_nw = 0
        right_nw = 0
        for x in range(w):
            p = off + x * 3
            if raw[p] < 242 or raw[p + 1] < 242 or raw[p + 2] < 242:
                if x < half_w:
                    left_nw += 1
                else:
                    right_nw += 1
        return left_nw, right_nw

    # Verify the main body above y=180 has balanced content on both halves.
    body_left = 0
    body_right = 0
    for y in range(150, 182, 4):
        l_nw, r_nw = row_non_white(y)
        body_left += l_nw
        body_right += r_nw
    if body_left < 80 or body_right < 80:
        return 0.0

    # Detect a sharp bottom transition where full-width page content ends and an
    # asymmetric white-margin footer band begins (left half drops to blank white
    # while right half still has scanner watermark pixels).
    for cliff_y in range(182, 194):
        prev_l, prev_r = row_non_white(cliff_y - 1)
        if prev_l < 30 or prev_r < 30:
            continue
        # Check rows starting at cliff_y + 1 for blank-left + marked-right footer
        wm_rows = 0
        max_left_below = 0
        for y in range(cliff_y + 1, h - 1):
            l_nw, r_nw = row_non_white(y)
            if l_nw > max_left_below:
                max_left_below = l_nw
            if l_nw <= 2 and r_nw >= 4:
                wm_rows += 1
        if max_left_below <= 3 and wm_rows >= 4:
            # Trim cleanly at cliff_y (or slightly above to avoid downscale bleed)
            ratio = round(1.0 - ((cliff_y - 0.5) / float(h)), 4)
            return max(0.06, min(0.09, ratio))
    return 0.0


def detect_pillarbox_bounds(raw: bytes, w: int, h: int) -> Tuple[int, int]:
    """
    Detect dark left/right pillarbox columns in an RGB24 frame.
    Returns (left_x, right_x) in [0, w].
    """
    y_start = max(1, h // 6)
    y_end = max(y_start + 1, h - h // 6)
    step = max(1, (y_end - y_start) // 24)
    ys = range(y_start, y_end, step)
    count = max(1, len(ys))

    def col_lum(x: int) -> float:
        total = 0.0
        for y in ys:
            p = (y * w + x) * 3
            total += (raw[p] + raw[p + 1] + raw[p + 2]) / 3.0
        return total / count

    left = 0
    for x in range(w // 2):
        if col_lum(x) > 18.0:
            left = x
            break

    right = w
    for x in range(w - 1, w // 2, -1):
        if col_lum(x) > 18.0:
            right = x + 1
            break

    active_w = right - left
    if active_w < int(w * 0.50) or active_w > int(w * 0.97):
        return 0, w
    return left, right


def _analyze_cover_candidate(raw: bytes, w: int, h: int) -> Dict[str, float]:
    left, right = detect_pillarbox_bounds(raw, w, h)
    active_w = max(1, right - left)

    y0 = int(h * 0.14)
    y1 = int(h * 0.90)
    x0 = left + max(1, int(active_w * 0.05))
    x1 = right - max(1, int(active_w * 0.05))

    white_cnt = 0
    dark_cnt = 0
    lum_sum = 0.0
    sat_sum = 0.0
    edge_sum = 0.0
    pix_cnt = 0

    for y in range(y0, y1, 2):
        row_off = y * w * 3
        for x in range(x0, x1 - 2, 2):
            p = row_off + x * 3
            r, g, b = raw[p], raw[p + 1], raw[p + 2]
            lum = (r + g + b) / 3.0
            sat = max(r, g, b) - min(r, g, b)
            lum_sum += lum
            sat_sum += sat
            if r > 232 and g > 232 and b > 232:
                white_cnt += 1
            if lum < 25.0:
                dark_cnt += 1
            pr = p + 6
            edge_sum += (abs(r - raw[pr]) + abs(g - raw[pr + 1]) + abs(b - raw[pr + 2])) / 3.0
            pix_cnt += 1

    pix_cnt = max(1, pix_cnt)
    white_ratio = white_cnt / pix_cnt
    dark_ratio = dark_cnt / pix_cnt
    mean_lum = lum_sum / pix_cnt
    mean_sat = sat_sum / pix_cnt
    edge_energy = edge_sum / pix_cnt

    # Inspect the top strip (y=2%..12%) for bright white-outlined overlay banners.
    ty0 = max(0, int(h * 0.02))
    ty1 = max(ty0 + 2, int(h * 0.125))
    tx0 = left + int(active_w * 0.15)
    tx1 = right - int(active_w * 0.15)
    top_white_edges = 0
    top_samples = 0
    for y in range(ty0, ty1):
        row_off = y * w * 3
        for x in range(tx0, max(tx0 + 1, tx1 - 2), 2):
            p = row_off + x * 3
            r, g, b = raw[p], raw[p + 1], raw[p + 2]
            pr = p + 6
            diff = (abs(r - raw[pr]) + abs(g - raw[pr + 1]) + abs(b - raw[pr + 2])) / 3.0
            if (r > 225 and g > 225 and b > 225) and diff > 30.0:
                top_white_edges += 1
            top_samples += 1
    top_banner_score = top_white_edges / max(1, top_samples)

    # Composite cleanliness score: reject white bumpers/outros & dark fades, reward colorful animation.
    score = mean_sat * 1.1 + min(edge_energy, 35.0) * 1.2
    if white_ratio > 0.25:
        score -= (white_ratio - 0.20) * 600.0
    if dark_ratio > 0.45:
        score -= (dark_ratio - 0.40) * 400.0
    if mean_lum < 48.0 or mean_lum > 220.0:
        score -= 150.0
    if top_banner_score > 0.015:
        score -= min(top_banner_score * 500.0, 40.0)

    return {
        "score": round(score, 2),
        "white_ratio": round(white_ratio, 4),
        "dark_ratio": round(dark_ratio, 4),
        "mean_lum": round(mean_lum, 2),
        "mean_sat": round(mean_sat, 2),
        "edge_energy": round(edge_energy, 2),
        "top_banner_score": round(top_banner_score, 4),
        "left_ratio": left / float(w),
        "right_ratio": right / float(w),
    }


def extract_episode_cover(
    video_path: str,
    out_webp: str,
    video_cut_sec: Optional[float] = None,
    crop_top: Optional[float] = None,
    width: int = 640,
    height: int = 360,
) -> Dict[str, Any]:
    """
    Extract a clean mid-episode animation cover frame into `cover.webp` using pure local ffmpeg.
    Samples candidate timestamps across [0.25, 0.35] of `video_cut_sec`, rejects white intermission/outro
    bumpers and dark fades, trims side pillarboxes, and optionally removes top watermark banners.
    """
    duration = probe_duration(video_path)
    anchor = duration
    if video_cut_sec is not None and video_cut_sec > 0:
        anchor = min(float(video_cut_sec), duration)
    src_w, src_h = probe_video_dimensions(video_path)

    # Primary sampling inside [0.25, 0.35] of animation segment
    ratios = [0.25, 0.28, 0.30, 0.33, 0.35]
    probe_w, probe_h = 320, max(120, int(round(320 * src_h / max(1, src_w))) // 2 * 2)
    candidates: List[Dict[str, Any]] = []

    for ratio in ratios:
        ts = max(0.5, min(duration - 0.5, anchor * ratio))
        res = run_cmd([
            "ffmpeg", "-v", "error",
            "-ss", f"{ts:.2f}", "-i", video_path,
            "-frames:v", "1",
            "-vf", f"scale={probe_w}:{probe_h}",
            "-f", "rawvideo", "-pix_fmt", "rgb24", "-",
        ])
        if len(res.stdout) < probe_w * probe_h * 3:
            continue
        metrics = _analyze_cover_candidate(res.stdout, probe_w, probe_h)
        metrics["timestamp_sec"] = round(ts, 2)
        metrics["ratio"] = ratio
        candidates.append(metrics)

    if not candidates:
        raise RuntimeError(f"failed to probe candidate cover frames for {video_path}")

    best = max(candidates, key=lambda c: c["score"])

    # Determine crop rectangle on source dimensions
    x_left = int(round(best["left_ratio"] * src_w))
    x_right = int(round(best["right_ratio"] * src_w))
    active_w = max(64, x_right - x_left)
    active_w = active_w - (active_w % 2)

    if crop_top is not None:
        eff_crop_top = crop_top
    else:
        # Auto-crop top ~11.2% when bright overlaid banner text or pillarboxed screen-recording is detected
        has_pillarbox = (best["left_ratio"] > 0.04 or best["right_ratio"] < 0.96)
        eff_crop_top = 0.112 if (best["top_banner_score"] > 0.008 or has_pillarbox) else 0.0

    y_top = int(round(src_h * eff_crop_top))
    y_top = y_top - (y_top % 2)
    active_h = max(64, src_h - y_top)
    active_h = active_h - (active_h % 2)

    os.makedirs(os.path.dirname(os.path.abspath(out_webp)), exist_ok=True)
    vf = (
        f"crop={active_w}:{active_h}:{x_left}:{y_top},"
        f"scale={width}:{height}:force_original_aspect_ratio=increase,"
        f"crop={width}:{height}"
    )
    run_cmd([
        "ffmpeg", "-y", "-v", "error",
        "-ss", f"{best['timestamp_sec']:.2f}", "-i", video_path,
        "-frames:v", "1",
        "-vf", vf,
        "-c:v", "libwebp", "-quality", "84",
        out_webp,
    ])

    return {
        "video": os.path.basename(video_path),
        "out": out_webp,
        "timestamp_sec": best["timestamp_sec"],
        "ratio": best["ratio"],
        "score": best["score"],
        "crop_top": eff_crop_top,
        "crop_box": [x_left, y_top, active_w, active_h],
        "bytes": os.path.getsize(out_webp),
    }


def split_pdf_to_webp(
    pdf_path: str,
    out_dir: str,
    max_pages: int = 0,
    crop_bottom: Optional[float] = None,
) -> List[str]:
    """
    Rasterize PDF pages into p01.webp, p02.webp, ... using PyMuPDF, pdftoppm, or macOS PDFKit.
    When `crop_bottom` is None (default), auto-detects and trims white-margin bottom scanner
    watermarks (~6%). Pass an explicit float (e.g. 0.06) to force cropping or 0.0 to disable.
    """
    if crop_bottom is not None and (crop_bottom < 0.0 or crop_bottom >= 0.35):
        raise ValueError(f"crop_bottom must be in [0.0, 0.35), got {crop_bottom}")
    os.makedirs(out_dir, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        png_paths: List[str] = []

        # Method 1: PyMuPDF if available
        try:
            import fitz  # type: ignore
            doc = fitz.open(pdf_path)
            total = len(doc) if max_pages <= 0 else min(len(doc), max_pages)
            for i in range(total):
                page = doc[i]
                pix = page.get_pixmap(dpi=150)
                p_out = os.path.join(tmp, f"p{i+1:02d}.png")
                pix.save(p_out)
                png_paths.append(p_out)
        except ImportError:
            pass

        # Method 2: pdftoppm if available
        if not png_paths and shutil.which("pdftoppm"):
            prefix = os.path.join(tmp, "page")
            cmd = ["pdftoppm", "-png", "-r", "150"]
            if max_pages > 0:
                cmd += ["-f", "1", "-l", str(max_pages)]
            cmd += [pdf_path, prefix]
            run_cmd(cmd)
            png_paths = sorted(glob.glob(os.path.join(tmp, "page-*.png")))

        # Method 3: macOS native PDFKit via swift
        if not png_paths and sys.platform == "darwin" and shutil.which("swift"):
            swift_src = os.path.join(tmp, "split.swift")
            with open(swift_src, "w", encoding="utf-8") as f:
                f.write(
                    """
import Foundation
import PDFKit
import AppKit

let args = CommandLine.arguments
let pdfPath = args[1]
let outDir = args[2]
let limit = Int(args[3]) ?? 0
guard let doc = PDFDocument(url: URL(fileURLWithPath: pdfPath)) else { exit(2) }
let count = limit > 0 ? min(doc.pageCount, limit) : doc.pageCount
for i in 0..<count {
    guard let page = doc.page(at: i) else { continue }
    let rect = page.bounds(for: .mediaBox)
    let scale = min(1400.0 / max(rect.width, 1), 1000.0 / max(rect.height, 1))
    let size = NSSize(width: rect.width * scale, height: rect.height * scale)
    let img = page.thumbnail(of: size, for: .mediaBox)
    if let tiff = img.tiffRepresentation,
       let rep = NSBitmapImageRep(data: tiff),
       let png = rep.representation(using: .png, properties: [:]) {
        let out = String(format: "%@/p%02d.png", outDir, i + 1)
        try? png.write(to: URL(fileURLWithPath: out))
    }
}
"""
                )
            run_cmd(["swift", swift_src, pdf_path, tmp, str(max_pages)])
            png_paths = sorted(glob.glob(os.path.join(tmp, "p*.png")))

        if not png_paths:
            raise RuntimeError("No PDF renderer available (install pymupdf, poppler/pdftoppm, or run on macOS)")

        webp_paths: List[str] = []
        for idx, png in enumerate(png_paths, start=1):
            out_webp = os.path.join(out_dir, f"p{idx:02d}.webp")
            eff_crop = detect_bottom_watermark_crop(png) if crop_bottom is None else crop_bottom
            if eff_crop > 0.001:
                vf = f"crop=iw:trunc(ih*{1.0 - eff_crop:.4f}/2)*2:0:0,scale='min(1280,iw)':-2"
            else:
                vf = "scale='min(1280,iw)':-2"
            run_cmd([
                "ffmpeg", "-y", "-v", "error",
                "-i", png,
                "-vf", vf,
                "-c:v", "libwebp", "-quality", "82",
                out_webp,
            ])
            webp_paths.append(out_webp)
        return webp_paths


def convert_image_to_webp(src_path: str, dst_webp: str, max_width: int = 900) -> None:
    os.makedirs(os.path.dirname(dst_webp), exist_ok=True)
    run_cmd([
        "ffmpeg", "-y", "-v", "error",
        "-i", src_path,
        "-vf", f"scale='min({max_width},iw)':-2",
        "-c:v", "libwebp", "-quality", "84",
        dst_webp,
    ])


def generate_fallback_card_svg(word: str, zh: str, out_svg: str) -> None:
    os.makedirs(os.path.dirname(out_svg), exist_ok=True)
    palette = [
        ("#FEF3C7", "#D97706", "#92400E"),
        ("#DBEAFE", "#2563EB", "#1E3A8A"),
        ("#DCFCE7", "#16A34A", "#14532D"),
        ("#FCE7F3", "#DB2777", "#831843"),
        ("#EDE9FE", "#7C3AED", "#4C1D95"),
    ]
    bg, border, fg = palette[sum(ord(c) for c in word) % len(palette)]
    safe_word = (word or "").replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
    safe_zh = (zh or "").replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
    svg = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 480">
  <rect x="12" y="12" width="616" height="456" rx="40" fill="{bg}" stroke="{border}" stroke-width="12"/>
  <circle cx="320" cy="185" r="88" fill="#FFFFFF" opacity="0.9"/>
  <text x="320" y="212" text-anchor="middle" font-family="sans-serif" font-size="84" font-weight="900" fill="{border}">{safe_word[:1].upper()}</text>
  <text x="320" y="346" text-anchor="middle" font-family="sans-serif" font-size="64" font-weight="900" fill="{fg}">{safe_word}</text>
  <text x="320" y="408" text-anchor="middle" font-family="sans-serif" font-size="34" font-weight="700" fill="{border}">{safe_zh}</text>
</svg>
"""
    with open(out_svg, "w", encoding="utf-8") as f:
        f.write(svg)


def synthesize_tts_mp3(text: str, out_mp3: str, rate: int = 160, voice: str = "Samantha") -> None:
    """
    Synthesize spoken English audio and normalize loudness to -16 LUFS.
    """
    os.makedirs(os.path.dirname(out_mp3), exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        raw_audio = os.path.join(tmp, "speech.aiff")
        produced = False
        if sys.platform == "darwin" and shutil.which("say"):
            r = subprocess.run(["say", "-v", voice, "-r", str(rate), "-o", raw_audio, text], capture_output=True)
            if r.returncode == 0 and os.path.exists(raw_audio) and os.path.getsize(raw_audio) > 512:
                produced = True
        if not produced and shutil.which("espeak-ng"):
            raw_audio = os.path.join(tmp, "speech.wav")
            r = subprocess.run(["espeak-ng", "-s", str(rate), "-w", raw_audio, text], capture_output=True)
            if r.returncode == 0 and os.path.exists(raw_audio) and os.path.getsize(raw_audio) > 512:
                produced = True

        if produced:
            run_cmd([
                "ffmpeg", "-y", "-v", "error",
                "-i", raw_audio,
                "-af", "loudnorm=I=-16:TP=-1.5:LRA=11",
                "-ar", "24000", "-ac", "1",
                "-c:a", "libmp3lame", "-b:a", "48k",
                out_mp3,
            ])
        else:
            # Clean gentle fallback chime when OS speech daemon is unavailable
            run_cmd([
                "ffmpeg", "-y", "-v", "error",
                "-f", "lavfi", "-i", "sine=frequency=523.25:duration=0.65",
                "-af", "afade=t=in:d=0.05,afade=t=out:st=0.45:d=0.2,loudnorm=I=-16:TP=-1.5:LRA=11",
                "-ar", "24000", "-ac", "1",
                "-c:a", "libmp3lame", "-b:a", "48k",
                out_mp3,
            ])


def slugify(text: str) -> str:
    s = re.sub(r"[^a-zA-Z0-9]+", "_", text.strip().lower()).strip("_")
    return s or "item"


def match_card_file(word: str, cards_dir: Optional[str], card_map: Dict[str, str]) -> Optional[str]:
    key = word.strip().lower()
    if key in card_map and os.path.exists(card_map[key]):
        return card_map[key]
    if not cards_dir or not os.path.isdir(cards_dir):
        return None
    for ext in ("jpg", "jpeg", "png", "webp", "svg"):
        candidate = os.path.join(cards_dir, f"{key}.{ext}")
        if os.path.exists(candidate):
            return candidate
    for fname in sorted(os.listdir(cards_dir)):
        low = fname.lower()
        if re.search(rf"(^|[^a-z]){re.escape(key)}([^a-z]|$)", low):
            full = os.path.join(cards_dir, fname)
            if os.path.isfile(full):
                return full
    return None


def build_lesson(
    video_path: str,
    spec: Dict[str, Any],
    out_week_dir: str,
    cards_dir: Optional[str] = None,
    book_pdf: Optional[str] = None,
    qa_dir: Optional[str] = None,
    crop_bottom: Optional[float] = None,
    cover_crop_top: Optional[float] = None,
) -> Dict[str, Any]:
    """
    Assemble a complete `<out_week_dir>/.lesson/<stem>/` sidecar package from a lesson spec.
    """
    stem = Path(video_path).stem
    lesson_root = os.path.join(out_week_dir, ".lesson")
    os.makedirs(lesson_root, exist_ok=True)
    # Mandatory .ignore sentinel so Jellyfin skips .lesson/
    ignore_path = os.path.join(lesson_root, ".ignore")
    if not os.path.exists(ignore_path):
        open(ignore_path, "wb").close()

    ep_dir = os.path.join(lesson_root, stem)
    cards_out = os.path.join(ep_dir, "cards")
    audio_out = os.path.join(ep_dir, "audio")
    book_out = os.path.join(ep_dir, "book")
    os.makedirs(cards_out, exist_ok=True)
    os.makedirs(audio_out, exist_ok=True)

    # 1. Cut-point detection (unless explicitly pinned in spec)
    cut_info = detect_cut_point(video_path, save_qa_dir=qa_dir)
    cut_sec = float(spec.get("video_cut_sec", cut_info["video_cut_sec"]))
    duration_sec = cut_info["duration_sec"]

    # 1b. Clean mid-animation episode cover frame
    cover_rel = "cover.webp"
    cover_info = extract_episode_cover(
        video_path,
        os.path.join(ep_dir, cover_rel),
        video_cut_sec=cut_sec,
        crop_top=cover_crop_top,
    )

    # 2. Prepare vocabulary flashcards & normal/slow audio
    vocab = spec.get("vocabulary", [])
    card_map = {k.lower(): v for k, v in spec.get("card_map", {}).items()}
    word_assets: Dict[str, Dict[str, str]] = {}

    for v in vocab:
        word = v["word"].strip()
        wslug = slugify(word)
        matched = match_card_file(word, cards_dir, card_map)
        if matched:
            rel_img = f"cards/{wslug}.webp"
            convert_image_to_webp(matched, os.path.join(ep_dir, rel_img))
        else:
            rel_img = f"cards/{wslug}.svg"
            generate_fallback_card_svg(word, v.get("zh", ""), os.path.join(ep_dir, rel_img))

        rel_norm = f"audio/{wslug}_normal.mp3"
        rel_slow = f"audio/{wslug}_slow.mp3"
        synthesize_tts_mp3(f"{word}!", os.path.join(ep_dir, rel_norm), rate=160)
        synthesize_tts_mp3(f"{word}.", os.path.join(ep_dir, rel_slow), rate=112)
        word_assets[word.lower()] = {
            "image": rel_img,
            "audio_normal": rel_norm,
            "audio_slow": rel_slow,
        }

    # 3. Build activities
    activities: List[Dict[str, Any]] = []
    act_seq = 1

    for v in vocab:
        word = v["word"].strip()
        wa = word_assets[word.lower()]
        activities.append({
            "id": f"act_{act_seq}",
            "type": "speak_card",
            "word": word,
            "phonetic": v.get("phonetic", ""),
            "zh": v.get("zh", ""),
            "prompt_text": f"Say: {word}!",
            "image": wa["image"],
            "audio_normal": wa["audio_normal"],
            "audio_slow": wa["audio_slow"],
            "auto_advance_sec": int(spec.get("auto_advance_sec", 8)),
        })
        act_seq += 1

    # Listen & pick quizzes (up to 2 quizzes from vocab)
    if len(vocab) >= 2:
        quiz_targets = spec.get("quiz_words") or [v["word"] for v in vocab[:2]]
        for qword in quiz_targets:
            qlow = qword.strip().lower()
            if qlow not in word_assets:
                continue
            qslug = slugify(qword)
            prompt_rel = f"audio/find_{qslug}.mp3"
            synthesize_tts_mp3(f"Which one is {qword}?", os.path.join(ep_dir, prompt_rel), rate=148)

            opts = []
            answer_id = ""
            for oidx, v in enumerate(vocab[:3], start=1):
                oid = f"opt_{oidx}"
                if v["word"].strip().lower() == qlow:
                    answer_id = oid
                opts.append({
                    "id": oid,
                    "label": v["word"].strip(),
                    "image": word_assets[v["word"].strip().lower()]["image"],
                })
            if not answer_id:
                continue
            activities.append({
                "id": f"act_{act_seq}",
                "type": "listen_pick",
                "prompt_text": f"Which one is {qword}?",
                "prompt_audio": prompt_rel,
                "options": opts,
                "answer_id": answer_id,
            })
            act_seq += 1

    # Optional picture book activity from PDF
    book_spec = spec.get("picture_book")
    pdf_src = book_pdf or (book_spec.get("pdf") if isinstance(book_spec, dict) else None)
    if pdf_src and os.path.exists(pdf_src):
        os.makedirs(book_out, exist_ok=True)
        max_pages = int(book_spec.get("max_pages", 0)) if isinstance(book_spec, dict) else 0
        eff_crop_bottom = crop_bottom
        if eff_crop_bottom is None and isinstance(book_spec, dict) and "crop_bottom" in book_spec:
            eff_crop_bottom = parse_crop_ratio(book_spec.get("crop_bottom"))
        webps = split_pdf_to_webp(pdf_src, book_out, max_pages=max_pages, crop_bottom=eff_crop_bottom)
        page_texts = book_spec.get("pages", []) if isinstance(book_spec, dict) else []
        book_pages: List[Dict[str, Any]] = []
        for idx, wp in enumerate(webps, start=1):
            p_meta = page_texts[idx - 1] if idx - 1 < len(page_texts) else {}
            text = p_meta.get("text", f"Page {idx}") if isinstance(p_meta, dict) else str(p_meta)
            audio_rel = f"audio/book_p{idx:02d}.mp3"
            synthesize_tts_mp3(text, os.path.join(ep_dir, audio_rel), rate=145)
            hotspots = []
            for hs in (p_meta.get("hotspots", []) if isinstance(p_meta, dict) else []):
                hw = hs["word"].strip().lower()
                hs_audio = hs.get("audio") or (word_assets[hw]["audio_normal"] if hw in word_assets else audio_rel)
                hotspots.append({
                    "word": hs["word"],
                    "x": hs.get("x", 0.25),
                    "y": hs.get("y", 0.25),
                    "w": hs.get("w", 0.5),
                    "h": hs.get("h", 0.45),
                    "audio": hs_audio,
                })
            book_pages.append({
                "page": idx,
                "image": f"book/{os.path.basename(wp)}",
                "text": text,
                "audio": audio_rel,
                "hotspots": hotspots,
            })
        activities.append({
            "id": f"act_{act_seq}",
            "type": "picture_book",
            "title": (book_spec.get("title") if isinstance(book_spec, dict) else None) or spec.get("title", "Story Time"),
            "pages": book_pages,
        })

    manifest = {
        "schema_version": SCHEMA_VERSION,
        "lesson_id": spec.get("lesson_id", f"lesson/{stem}"),
        "title": spec.get("title", f"Lesson {stem}"),
        "cover": cover_rel,
        "level": spec.get("level", "S1"),
        "age_range": spec.get("age_range", "2-4"),
        "media": {
            "relative_path": spec.get("relative_path", os.path.basename(video_path)),
            "video_cut_sec": round(cut_sec, 2),
            "duration_sec": round(duration_sec, 2),
        },
        "vocabulary": vocab,
        "activities": activities,
        "reward": {
            "stars": int(spec.get("stars", 3)),
            "sticker_id": spec.get("sticker_id", f"star_{slugify(spec.get('lesson_id', stem))}"),
        },
    }

    manifest_path = os.path.join(ep_dir, "manifest.json")
    with open(manifest_path, "w", encoding="utf-8") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=2)

    qa_report = validate_lesson_dir(ep_dir)
    qa_report["cut_detection"] = cut_info
    qa_report["cover_extraction"] = cover_info
    return qa_report


def validate_lesson_dir(ep_dir: str) -> Dict[str, Any]:
    """
    QA Gate: verify manifest.json v1 schema, bounds, and non-empty existence of every referenced asset.
    """
    errors: List[str] = []
    manifest_path = os.path.join(ep_dir, "manifest.json")
    if not os.path.isfile(manifest_path):
        return {"ok": False, "lesson_dir": ep_dir, "errors": ["missing manifest.json"]}

    with open(manifest_path, "r", encoding="utf-8") as f:
        m = json.load(f)

    if m.get("schema_version") != SCHEMA_VERSION:
        errors.append(f"invalid schema_version: {m.get('schema_version')}")
    if not m.get("lesson_id"):
        errors.append("missing lesson_id")
    if not m.get("title"):
        errors.append("missing title")

    media = m.get("media", {})
    cut_sec = float(media.get("video_cut_sec", -1))
    dur_sec = float(media.get("duration_sec", 0))
    if cut_sec < 0 or (dur_sec > 0 and cut_sec > dur_sec + 1.0):
        errors.append(f"invalid cut bounds: cut={cut_sec}, dur={dur_sec}")

    checked_assets = 0

    def check_asset(rel: Optional[str], ctx: str) -> None:
        nonlocal checked_assets
        if not rel:
            return
        if rel.startswith("/") or ".." in Path(rel).parts:
            errors.append(f"{ctx}: unsafe path {rel}")
            return
        full = os.path.join(ep_dir, rel)
        if not os.path.isfile(full) or os.path.getsize(full) == 0:
            errors.append(f"{ctx}: missing or empty asset {rel}")
        else:
            checked_assets += 1

    if m.get("cover"):
        check_asset(m.get("cover"), "cover")

    acts = m.get("activities", [])
    if not acts:
        errors.append("activities is empty")

    for act in acts:
        aid = act.get("id", "?")
        atype = act.get("type")
        if atype == "speak_card":
            check_asset(act.get("image"), aid)
            check_asset(act.get("audio_normal"), aid)
            check_asset(act.get("audio_slow"), aid)
        elif atype == "listen_pick":
            check_asset(act.get("prompt_audio"), aid)
            opts = act.get("options", [])
            if len(opts) < 2:
                errors.append(f"{aid}: fewer than 2 options")
            if act.get("answer_id") not in {o.get("id") for o in opts}:
                errors.append(f"{aid}: answer_id not in options")
            for o in opts:
                check_asset(o.get("image"), f"{aid}/{o.get('id')}")
        elif atype == "picture_book":
            pages = act.get("pages", [])
            if not pages:
                errors.append(f"{aid}: no book pages")
            for p in pages:
                check_asset(p.get("image"), f"{aid}/p{p.get('page')}")
                check_asset(p.get("audio"), f"{aid}/p{p.get('page')}")
                for hs in p.get("hotspots", []):
                    check_asset(hs.get("audio"), f"{aid}/p{p.get('page')}/{hs.get('word')}")
        else:
            errors.append(f"{aid}: unknown activity type {atype}")

    return {
        "ok": len(errors) == 0,
        "lesson_dir": ep_dir,
        "lesson_id": m.get("lesson_id"),
        "video_cut_sec": cut_sec,
        "duration_sec": dur_sec,
        "activities_count": len(acts),
        "checked_assets": checked_assets,
        "errors": errors,
    }


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description="KidsTV Curriculum Remastering Pipeline CLI")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_cut = sub.add_parser("detect-cut", help="Detect animation-to-interactive cut point in a video")
    p_cut.add_argument("video", help="Path to local video file")
    p_cut.add_argument("--interval", type=float, default=2.0)
    p_cut.add_argument("--min-sec", type=float, default=0.0)
    p_cut.add_argument("--save-qa-dir", default=None)

    p_pdf = sub.add_parser("split-pdf", help="Split a local picture-book PDF into WebP pages")
    p_pdf.add_argument("pdf", help="Path to local PDF")
    p_pdf.add_argument("--out-dir", required=True)
    p_pdf.add_argument("--max-pages", type=int, default=0)
    p_pdf.add_argument(
        "--crop-bottom",
        default="auto",
        help="Bottom crop ratio to strip scanner watermarks: 'auto' (default), float e.g. 0.06, or 0 to disable",
    )

    p_cover = sub.add_parser("extract-cover", help="Extract a clean mid-animation episode cover WebP")
    p_cover.add_argument("video", help="Path to local video file")
    p_cover.add_argument("--out", required=True, help="Output WebP path (e.g. .lesson/01/cover.webp)")
    p_cover.add_argument("--cut-sec", type=float, default=None, help="Known video_cut_sec (defaults to video duration)")
    p_cover.add_argument(
        "--crop-top",
        default="auto",
        help="Top crop ratio to remove overlaid banners: 'auto' (default), float e.g. 0.12, or 0 to disable",
    )
    p_cover.add_argument("--update-manifest", default=None, help="Optional manifest.json to record cover: 'cover.webp'")

    p_tts = sub.add_parser("tts", help="Generate -16 LUFS normalized spoken English MP3")
    p_tts.add_argument("text", help="Text to speak")
    p_tts.add_argument("--out", required=True)
    p_tts.add_argument("--rate", type=int, default=160)
    p_tts.add_argument("--voice", default="Samantha")

    p_build = sub.add_parser("build", help="Build a .lesson/<stem> sidecar from video + JSON spec")
    p_build.add_argument("--video", required=True)
    p_build.add_argument("--spec", required=True)
    p_build.add_argument("--out-week-dir", required=True)
    p_build.add_argument("--cards-dir", default=None)
    p_build.add_argument("--book-pdf", default=None)
    p_build.add_argument("--qa-dir", default=None)
    p_build.add_argument("--crop-bottom", default="auto")
    p_build.add_argument("--cover-crop-top", default="auto")

    p_qa = sub.add_parser("qa", help="Validate a generated .lesson/<stem> package")
    p_qa.add_argument("lesson_dir")

    args = parser.parse_args(argv)
    if args.cmd == "detect-cut":
        res = detect_cut_point(args.video, interval=args.interval, min_sec=args.min_sec, save_qa_dir=args.save_qa_dir)
        print(json.dumps(res, ensure_ascii=False, indent=2))
        return 0
    if args.cmd == "split-pdf":
        pages = split_pdf_to_webp(
            args.pdf,
            args.out_dir,
            max_pages=args.max_pages,
            crop_bottom=parse_crop_ratio(args.crop_bottom),
        )
        print(json.dumps({"pages": pages, "count": len(pages)}, ensure_ascii=False, indent=2))
        return 0
    if args.cmd == "extract-cover":
        info = extract_episode_cover(
            args.video,
            args.out,
            video_cut_sec=args.cut_sec,
            crop_top=parse_crop_ratio(args.crop_top),
        )
        if args.update_manifest:
            with open(args.update_manifest, "r", encoding="utf-8") as f:
                manifest_data = json.load(f)
            manifest_data["cover"] = os.path.basename(args.out)
            with open(args.update_manifest, "w", encoding="utf-8") as f:
                json.dump(manifest_data, f, ensure_ascii=False, indent=2)
            info["manifest_updated"] = args.update_manifest
        print(json.dumps(info, ensure_ascii=False, indent=2))
        return 0
    if args.cmd == "tts":
        synthesize_tts_mp3(args.text, args.out, rate=args.rate, voice=args.voice)
        print(json.dumps({"out": args.out, "bytes": os.path.getsize(args.out)}, indent=2))
        return 0
    if args.cmd == "build":
        with open(args.spec, "r", encoding="utf-8") as f:
            spec = json.load(f)
        report = build_lesson(
            video_path=args.video,
            spec=spec,
            out_week_dir=args.out_week_dir,
            cards_dir=args.cards_dir,
            book_pdf=args.book_pdf,
            qa_dir=args.qa_dir,
            crop_bottom=parse_crop_ratio(args.crop_bottom),
            cover_crop_top=parse_crop_ratio(args.cover_crop_top),
        )
        print(json.dumps(report, ensure_ascii=False, indent=2))
        return 0 if report["ok"] else 1
    if args.cmd == "qa":
        report = validate_lesson_dir(args.lesson_dir)
        print(json.dumps(report, ensure_ascii=False, indent=2))
        return 0 if report["ok"] else 1
    return 1


if __name__ == "__main__":
    sys.exit(main())
