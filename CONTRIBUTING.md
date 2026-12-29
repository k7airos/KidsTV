# Contributing to KidsTV

Thank you for your interest in contributing to **KidsTV**! KidsTV is an open-source TV + Companion interactive kids English learning system built with a Go companion engine (`server/`), an Android TV Leanback client (`clients/android-tv/`), an NSGo cross-platform client (`clients/nsgo-app/`), and a Python curriculum pipeline (`pipeline/`).

## 1. Before You Open a Pull Request

- For bugs, open an issue describing your environment (TV/device model, Android/OS version, WebView version, Go version, and Jellyfin version if applicable).
- For large features, protocol changes (`manifest.json` or WebSocket events), or UI overhauls, open a Feature Request issue first to align on scope and cross-client compatibility.
- Keep PRs focused: one bug fix or cohesive feature per PR, without unrelated formatting churn.

## 2. Copyright & Privacy Red Lines (Strictly Enforced)

Contributions containing any of the following will be rejected immediately:

- **No third-party copyrighted curriculum assets**: Never commit commercial course videos, audio tracks, scanned flashcards, picture-book PDFs, or proprietary transcripts. Sample content in `examples/` must be 100% original (CC0 / MIT / Apache-2.0) or synthetically generated.
- **No personal infrastructure secrets**: Never commit private LAN IPs, SSH configs, Jellyfin tokens, API keys, signing keystores, or personal family profiles.

## 3. Local Development & Testing

### Companion Engine (`server/`)

```bash
cd server
go test ./...
go run ./cmd/kidstv -lessons ../examples
```

> **TV WebView Compatibility Rule**: All HTML/CSS/JS served to `/tv` must stay **100% LAN-offline self-contained** (no external CDN scripts/fonts) and **ES2019 / Chromium 83 compatible** — avoid Flexbox `gap` (use margins or CSS Grid), `Array.prototype.at()`, `Object.hasOwn()`, `crypto.randomUUID()`, `structuredClone()`, and CSS `:has()`.

### Android TV Client (`clients/android-tv/`)

Requires OpenJDK 17+ and Android SDK (API 30+). Must remain compatible with both 32-bit `armeabi-v7a` and 64-bit `arm64-v8a` Leanback TVs without introducing mandatory 64-bit native `.so` dependencies.

### Lesson Pipeline (`pipeline/`)

```bash
cd pipeline
python3 -m unittest discover -s tests
```

## 4. Coding Conventions

- **Commit Messages**: Follow [Conventional Commits](https://www.conventionalcommits.org/) (e.g., `feat(server): ...`, `fix(tv): ...`, `docs: ...`).
- **Zero-Intrusion Jellyfin Integration**: Interact with Jellyfin solely over its documented HTTP REST API. Never require Jellyfin core modifications, and always write `.ignore` inside `.lesson/` sidecar directories.
- **Elder-Friendly UX**: Every TV interactive activity must remain usable via D-Pad or automatic pacing even when no phone/tablet companion is paired.

## 5. Contributor License Agreement (CLA)

KidsTV is **dual-licensed** under the **GNU Affero General Public License v3.0** ([`LICENSE`](LICENSE)) and a **commercial license** offered by the maintainer (**Kairos**). Because a standard DCO alone does not grant relicensing rights for commercial dual-licensing, accepting external contributions requires a Contributor License Agreement (CLA).

By submitting a Pull Request to this repository, you confirm and agree that:

1. You have the legal authority to submit the contribution (and, if submitted on behalf of an employer, you have permission to do so), and the contribution contains no unauthorized third-party copyrighted curriculum material.
2. You grant **Kairos** (the KidsTV maintainer) a perpetual, worldwide, non-exclusive, no-charge, royalty-free, irrevocable copyright and patent license to reproduce, prepare derivative works of, publicly display, publicly perform, sublicense, and distribute your contribution under **both** the GNU Affero General Public License v3.0 (or later) and any commercial/proprietary license terms offered for KidsTV.
3. You retain ownership of the copyright in your own contribution.

If you are unable to agree to this CLA, please do not submit a Pull Request (you are still welcome to fork the repository under AGPL-3.0).
