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
            self.assertTrue(os.path.exists(os.path.join(td, ".lesson", "demo", "manifest.json")))


if __name__ == "__main__":
    unittest.main()
