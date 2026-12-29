# KidsTV Curriculum Pipeline (`pipeline/`)

Reusable offline CLI for generating non-destructive `.lesson/` sidecar packages from locally owned kids English videos, flashcards, and picture-book PDFs.

## Features

- **`detect-cut`**: Samples video edges via a single-pass `ffmpeg` raw RGB24 pipe, detects the sustained landscape-animation → interactive-UI transition, refines to `0.5s` precision, and optionally saves before/after QA frames.
- **`split-pdf`**: Rasterizes picture-book PDFs to `book/p01.webp`... using PyMuPDF (`fitz`), `pdftoppm`, or native macOS `PDFKit`, with `--crop-bottom auto|0.06|0` to strip white-margin bottom scanner watermarks cleanly.
- **`extract-cover`**: Samples mid-animation frames (`video_cut_sec * 0.25..0.35`), rejects white bumpers/outros and dark fades, trims pillarboxes and optional top banners (`--crop-top auto|0.12|0`), and writes a clean 16:9 `cover.webp`.
- **`tts`**: Synthesizes English speech (`say` / `espeak-ng`) normalized to `-16 LUFS` via `ffmpeg loudnorm`.
- **`build`**: Creates `.lesson/.ignore` (preventing Jellyfin indexing), extracts `cover.webp`, matches local flashcard images (with SVG fallback), builds `manifest.json` v1, and executes the automated QA gate.
- **`qa`**: Validates `manifest.json` v1 schema, cut-point bounds, path safety, and non-empty existence of every referenced asset.

## Usage

```bash
# Detect cut point
python3 pipeline/kidstv_pipeline.py detect-cut /path/to/01.mp4 --save-qa-dir /tmp/qa

# Extract a clean mid-animation cover frame and record it in manifest.json
python3 pipeline/kidstv_pipeline.py extract-cover /path/to/01.mp4 \
  --cut-sec 291.0 \
  --out /path/to/.lesson/01/cover.webp \
  --update-manifest /path/to/.lesson/01/manifest.json

# Split a scanned picture-book PDF (auto-strips bottom scanner watermark, or pass --crop-bottom 0.06)
python3 pipeline/kidstv_pipeline.py split-pdf /path/to/book.pdf \
  --out-dir /path/to/.lesson/01/book \
  --crop-bottom auto

# Build a sidecar package
python3 pipeline/kidstv_pipeline.py build \
  --video /path/to/01.mp4 \
  --spec /path/to/lesson_spec.json \
  --out-week-dir /path/to/week_dir \
  --cards-dir /path/to/cards \
  --book-pdf /path/to/book.pdf

# Validate an existing lesson (e.g., built-in open-source demo)
python3 pipeline/kidstv_pipeline.py qa examples/demo-lesson
```

## Tests

```bash
python3 -m unittest discover -s pipeline/tests -v
```
