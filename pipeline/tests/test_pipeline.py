import json
import os
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import kidstv_pipeline as kp


class PipelineTests(unittest.TestCase):
    def test_qa_validates_demo_lesson(self):
        demo_dir = Path(__file__).resolve().parents[2] / "examples" / "demo-lesson"
        report = kp.validate_lesson_dir(str(demo_dir))
        self.assertTrue(report["ok"], f"Demo QA failed: {report}")
        self.assertGreaterEqual(report["checked_assets"], 10)

    def test_build_on_demo_video(self):
        demo_video = Path(__file__).resolve().parents[2] / "examples" / "demo-lesson" / "demo.mp4"
        with tempfile.TemporaryDirectory() as td:
            spec = {
                "lesson_id": "test/unit01/01",
                "title": "Test Colors",
                "video_cut_sec": 5.5,
                "vocabulary": [
                    {"word": "red", "phonetic": "/red/", "zh": "红色"},
                    {"word": "blue", "phonetic": "/bluː/", "zh": "蓝色"},
                ],
            }
            report = kp.build_lesson(str(demo_video), spec, td)
            self.assertTrue(report["ok"], f"Build QA failed: {report}")
            self.assertTrue(os.path.exists(os.path.join(td, ".lesson", ".ignore")))
            ep_dir = os.path.join(td, ".lesson", "demo")
            self.assertTrue(os.path.exists(os.path.join(ep_dir, "manifest.json")))
            self.assertTrue(os.path.exists(os.path.join(ep_dir, "cover.webp")))
            with open(os.path.join(ep_dir, "manifest.json"), "r", encoding="utf-8") as f:
                m = json.load(f)
            self.assertEqual(m.get("cover"), "cover.webp")

    def test_extract_cover_and_crop_ratio_parsing(self):
        demo_video = Path(__file__).resolve().parents[2] / "examples" / "demo-lesson" / "demo.mp4"
        with tempfile.TemporaryDirectory() as td:
            out_cover = os.path.join(td, "cover.webp")
            info = kp.extract_episode_cover(str(demo_video), out_cover, video_cut_sec=6.0, crop_top=0.0)
            self.assertTrue(os.path.isfile(out_cover))
            self.assertGreater(info["bytes"], 200)
            self.assertGreaterEqual(info["timestamp_sec"], 1.0)
            self.assertLessEqual(info["timestamp_sec"], 2.5)
        self.assertIsNone(kp.parse_crop_ratio("auto"))
        self.assertAlmostEqual(kp.parse_crop_ratio("0.06"), 0.06)
        with self.assertRaises(ValueError):
            kp.parse_crop_ratio("0.5")

    def test_detect_bottom_watermark_crop_synthetic(self):
        # Generate a synthetic 160x200 image with content in y=0..186, white gap y=187..190,
        # and a right-only dark footer watermark in y=191..197.
        with tempfile.TemporaryDirectory() as td:
            raw_path = os.path.join(td, "scan.png")
            w, h = 160, 200
            buf = bytearray([255] * (w * h * 3))
            # Page body
            for y in range(10, 185):
                for x in range(10, 150):
                    p = (y * w + x) * 3
                    buf[p : p + 3] = bytes((80, 120, 160))
            # Bottom-right scanner watermark only
            for y in range(191, 197):
                for x in range(105, 148):
                    p = (y * w + x) * 3
                    buf[p : p + 3] = bytes((40, 40, 40))
            import subprocess
            subprocess.run(
                [
                    "ffmpeg", "-y", "-v", "error",
                    "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{w}x{h}",
                    "-i", "-", raw_path,
                ],
                input=bytes(buf),
                check=True,
            )
            ratio = kp.detect_bottom_watermark_crop(raw_path)
            self.assertGreaterEqual(ratio, 0.055)
            self.assertLessEqual(ratio, 0.085)

            # Clean borderless page should return 0.0
            clean_path = os.path.join(td, "clean.png")
            clean_buf = bytearray([100] * (w * h * 3))
            subprocess.run(
                [
                    "ffmpeg", "-y", "-v", "error",
                    "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{w}x{h}",
                    "-i", "-", clean_path,
                ],
                input=bytes(clean_buf),
                check=True,
            )
            self.assertEqual(kp.detect_bottom_watermark_crop(clean_path), 0.0)


if __name__ == "__main__":
    unittest.main()
