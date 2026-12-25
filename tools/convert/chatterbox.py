"""Makes the small encoder of Chatterbox Nano, which takes in a recording of a voice.

Large tables that a matrix product uses become 8-bit numbers, and the product is
done with them. The other large tables are stored in half precision, and turned
back into 32-bit numbers when the model is loaded.

    python chatterbox.py <folder with onnx/speech_encoder.onnx> <output folder>
"""
import os
import sys

import numpy as np
import onnx
from onnx import helper, numpy_helper

BLOCK = 32  # numbers that share a scale
LARGE = 4096  # numbers in a table that is worth the effort


def graphs(graph):
    """Yields a graph and the graphs inside its nodes."""
    yield graph
    for node in graph.node:
        for a in node.attribute:
            if a.type == onnx.AttributeProto.GRAPH:
                yield from graphs(a.g)


def join_copies(graph):
    """Lets every node read a table itself instead of a copy of it."""
    tables = {t.name for t in graph.initializer}
    copies = {n.output[0]: n.input[0] for n in graph.node if n.op_type == "Identity" and n.input[0] in tables}
    for g in graphs(graph):
        for node in g.node:
            for i, name in enumerate(node.input):
                node.input[i] = copies.get(name, name)
    replace(graph.node, [n for n in graph.node if n.output[0] not in copies])


def shrink_products(graph):
    """Turns products with a large table into products with 8-bit numbers."""
    tables = {t.name: t for t in graph.initializer}
    nodes, added = [], {}
    for node in graph.node:
        table = tables.get(node.input[1]) if node.op_type == "MatMul" else None
        if table is None or len(table.dims) != 2 or np.prod(table.dims) < LARGE:
            nodes.append(node)
            continue
        small, scale = to_8_bits(numpy_helper.to_array(table))
        names = table.name + "_q", table.name + "_s"
        added[names[0]], added[names[1]] = small, scale
        nodes.append(helper.make_node(
            "MatMulNBits", [node.input[0], *names], node.output, name=node.name, domain="com.microsoft",
            K=table.dims[0], N=table.dims[1], bits=8, block_size=BLOCK, accuracy_level=4))
    replace(graph.node, nodes)
    graph.initializer.extend(numpy_helper.from_array(a, name) for name, a in added.items())


def to_8_bits(weights):
    """Returns the numbers by column and block, 128 standing for zero, and the scale of each block."""
    columns = weights.T
    rest = -columns.shape[1] % BLOCK
    blocks = np.pad(columns, ((0, 0), (0, rest))).reshape(len(columns), -1, BLOCK)
    scale = np.maximum(np.abs(blocks).max(2), 1e-12).astype(np.float32) / 127
    small = np.clip(np.rint(blocks / scale[..., None]), -127, 127) + 128
    return small.astype(np.uint8), scale.reshape(-1)


def halve_tables(graph):
    """Stores the other large tables in half precision."""
    tables, nodes = [], []
    for table in graph.initializer:
        if table.data_type == onnx.TensorProto.FLOAT and np.prod(table.dims) >= LARGE:
            weights = numpy_helper.to_array(table)
            if np.abs(weights).max() < 65504:
                half = table.name + "_h"
                nodes.append(helper.make_node("Cast", [half], [table.name], name=half, to=onnx.TensorProto.FLOAT))
                table = numpy_helper.from_array(weights.astype(np.float16), half)
        tables.append(table)
    replace(graph.initializer, tables)
    replace(graph.node, nodes + list(graph.node))


def drop_unused(graph):
    used = {name for g in graphs(graph) for node in g.node for name in node.input}
    replace(graph.initializer, [t for t in graph.initializer if t.name in used])


def replace(field, items):
    items = list(items)
    del field[:]
    field.extend(items)


def main(source, target):
    model = onnx.load(os.path.join(source, "onnx", "speech_encoder.onnx"))
    join_copies(model.graph)
    shrink_products(model.graph)
    drop_unused(model.graph)
    halve_tables(model.graph)
    model.opset_import.append(helper.make_opsetid("com.microsoft", 1))
    onnx.save(model, os.path.join(target, "speech_encoder_int8.onnx"))


if __name__ == "__main__":
    main(*sys.argv[1:])
