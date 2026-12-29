# KidsTV Curriculum Pipeline (`pipeline/`)

Reusable offline CLI for generating non-destructive `.lesson/` sidecar packages from locally owned kids English videos, flashcards, and picture-book PDFs.

## Features

- **`detect-cut`**: Samples video edges via a single-pass `ffmpeg` raw RGB24 pipe, detects the sustained landscape-animation → interactive-UI transition, refines to `0.5s` precision, and optionally saves before/after QA frames.
- **`split-pdf`**: Rasterizes picture-book PDFs to `book/p01.webp`... using PyMuPDF (`fitz`), `pdftoppm`, or native macOS `PDFKit`.
- **`tts`**: Synthesizes English speech (`say` / `espeak-ng`) normalized to `-16 LUFS` via `ffmpeg loudnorm`.
- **`build`**: Creates `.lesson/.ignore` (preventing Jellyfin indexing), matches local flashcard images (with SVG fallback), builds `manifest.json` v1, and executes the automated QA gate.
- **`qa`**: Validates `manifest.json` v1 schema, cut-point bounds, path safety, and non-empty existence of every referenced asset.

## Usage

```bash
# Detect cut point
python3 pipeline/kidstv_pipeline.py detect-cut /path/to/01.mp4 --save-qa-dir /tmp/qa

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
