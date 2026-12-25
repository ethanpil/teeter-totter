"""Moves the weights of Qwen3-TTS's language model into a file beside it.

The numbers stay the same. ONNX Runtime reads such a file piece by piece while it
loads the model, instead of keeping all of it in memory twice, which saves about
1 GB. The model finds the file by its name, so the two must stay together and
keep their names.

    python qwen.py <folder with talker_q8.onnx> <output folder>
"""
import os
import sys

import onnx


def main(source, target):
    model = onnx.load(os.path.join(source, "talker_q8.onnx"))
    onnx.save(model, os.path.join(target, "talker_q8.onnx"), save_as_external_data=True,
              all_tensors_to_one_file=True, location="talker_q8.data", size_threshold=1024)


if __name__ == "__main__":
    main(*sys.argv[1:])
