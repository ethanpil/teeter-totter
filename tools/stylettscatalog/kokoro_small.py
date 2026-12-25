"""Makes the small Kokoro model from the original one.

Every large table of weights is stored as 8-bit numbers with one scale per output
channel, and turned back into 32-bit numbers when the model is loaded. The
arithmetic does not change, so speed and sound stay nearly the same.

    pip install onnx==1.24.0 numpy
    python kokoro_small.py model.onnx kokoro-v1.0-w8.onnx

Another version of onnx may write other bytes. Then update files.json.
Set "ownPublished" there once the file is in the models release.
"""
import sys

import numpy as np
import onnx
from onnx import helper, numpy_helper


def output_axes(graph):
    """Returns the axis of the output channels for each table of weights."""
    names = {t.name for t in graph.initializer}
    axes = {}
    for node in graph.node:
        if node.op_type == "Conv":
            axes.setdefault(node.input[1], 0)
        elif node.op_type == "ConvTranspose":
            axes.setdefault(node.input[1], 1)
        elif node.op_type == "MatMul" and node.input[1] in names:
            axes.setdefault(node.input[1], 1)
        elif node.op_type == "Gemm":
            flipped = any(a.name == "transB" and a.i for a in node.attribute)
            axes.setdefault(node.input[1], 0 if flipped else 1)
        elif node.op_type == "LSTM":
            axes.setdefault(node.input[1], 1)
            axes.setdefault(node.input[2], 1)
        elif node.op_type == "Gather" and node.input[0] in names:
            axes.setdefault(node.input[0], 0)
    return axes


def shrink(graph):
    tables = {t.name: t for t in graph.initializer}
    nodes = []
    for name, axis in output_axes(graph).items():
        table = tables.get(name)
        if table is None or table.data_type != onnx.TensorProto.FLOAT:
            continue
        weights = numpy_helper.to_array(table)
        if weights.size < 2048 or weights.ndim < 2:
            continue
        axis = min(axis, weights.ndim - 1)
        others = tuple(i for i in range(weights.ndim) if i != axis)
        scale = np.maximum(np.abs(weights).max(others), 1e-12).astype(np.float32) / 127
        shape = [1] * weights.ndim
        shape[axis] = -1
        small = np.clip(np.rint(weights / scale.reshape(shape)), -127, 127).astype(np.int8)
        graph.initializer.remove(table)
        graph.initializer.extend([
            numpy_helper.from_array(small, name + "_q"),
            numpy_helper.from_array(scale, name + "_s"),
        ])
        nodes.append(helper.make_node(
            "DequantizeLinear", [name + "_q", name + "_s"], [name], name=name + "_dq", axis=axis))
    for i, node in enumerate(nodes):
        graph.node.insert(i, node)


def main(source, target):
    model = onnx.load(source)
    shrink(model.graph)
    onnx.checker.check_model(model)
    onnx.save(model, target)


if __name__ == "__main__":
    main(*sys.argv[1:])
