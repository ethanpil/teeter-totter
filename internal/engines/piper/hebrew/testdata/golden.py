"""Writes golden.json: what piper-tts 1.9.2 makes of the lines in sentences.txt.

    /path/to/venv/bin/python golden.py

Needs only `pip install piper-tts==1.9.2`; that wheel contains the Nakdimon model.
"""
import json
from pathlib import Path

from piper_tts.phonemize_hebrew import HebrewPhonemizer

here = Path(__file__).parent
phonemizer = HebrewPhonemizer()
cases = []
for line in (here / "sentences.txt").read_text("utf-8").splitlines():
    if not line or line.startswith("#"):
        continue
    text = line.replace("\\n", "\n").replace("\\t", "\t")
    cases.append({
        "text": text,
        "niqqud": phonemizer.diacritizer(text),
        "phonemes": ["".join(s) for s in phonemizer.phonemize(text)],
    })
(here / "golden.json").write_text(json.dumps(cases, ensure_ascii=False, indent=1) + "\n", "utf-8")
print(len(cases), "cases")
