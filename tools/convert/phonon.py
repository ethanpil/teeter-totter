"""Makes the two versions of Phonon 31M from the ONNX files of onnx-community.

w16: the weights are stored as 16-bit numbers and turned back into 32-bit numbers
when the model is loaded. The arithmetic does not change, so the speed and the
sound stay nearly the same.

int8rr: the network that writes the speech multiplies with 8-bit weights. They
only go from -64 to 64: 2 products of up to 255 * 64 fit into 16 bits, and with
the full range they do not. Processors with AVX2 but without VNNI, such as those
of most computers from 2013 to 2019, then cut them off and calculate wrongly.
The file is the same to the last byte as the one that quantize_dynamic of
onnxruntime 1.28.0 makes with QInt8, per_channel and reduce_range.

    python phonon.py <folder with the onnx folder> <output folder>
"""
import os
import sys

import numpy as np
import onnx
from onnx import TensorProto, helper, numpy_helper

LARGEST = 64  # of the 8-bit weights


def half(weights):
    small = weights.astype(np.float16)
    if not np.isfinite(small).all():
        raise ValueError("a weight is too large for 16 bits")
    return small


def to_float(source, result, name=None):
    return helper.make_node("Cast", [source], [result], name, to=TensorProto.FLOAT)


def is_table(tensor):
    return tensor.data_type == TensorProto.FLOAT and np.prod(tensor.dims) > 256


def store_as_16_bits(graph):
    casts = []
    for table in graph.initializer:
        if is_table(table):
            name = table.name
            small = name + "_f16"
            table.CopyFrom(numpy_helper.from_array(half(numpy_helper.to_array(table)), small))
            casts.append(to_float(small, name, "cast_" + small))
    for node in graph.node:
        for value in node.attribute if node.op_type == "Constant" else []:
            if value.name == "value" and is_table(value.t):
                name = node.output[0]
                node.output[0] = name + "_f16"
                value.t.CopyFrom(numpy_helper.from_array(half(numpy_helper.to_array(value.t))))
                casts.append(to_float(node.output[0], name))
    constants = [n for n in graph.node if n.op_type == "Constant"]
    others = [n for n in graph.node if n.op_type != "Constant"]
    replace(graph.node, constants + casts + others)


def replace(field, items):
    items = [type(i).FromString(i.SerializeToString()) for i in items]  # clearing the field empties its items
    del field[:]
    field.extend(items)


def quantize(weights):
    """Returns 8-bit weights and the scale of each column."""
    scales = np.abs(weights).max(0) / np.float32(LARGEST)
    return np.rint(weights / scales).astype(np.int8), scales


def multiply_with_8_bits(graph):
    """Replaces every multiplication of a matrix with weights."""
    tables = {t.name: t for t in graph.initializer}
    nodes, small_tables, done = [], [], set()
    for node in graph.node:
        if node.op_type != "MatMul" or node.input[1] not in tables:
            nodes.append(node)
            continue
        data, weights = node.input
        if data not in done:
            done.add(data)
            parts = [data + "_quantized", data + "_scale", data + "_zero_point"]
            nodes.append(helper.make_node("DynamicQuantizeLinear", [data], parts, data + "_QuantizeLinear"))
        if weights not in done:
            done.add(weights)
            small, scales = quantize(numpy_helper.to_array(tables[weights]))
            small_tables += [
                helper.make_tensor(weights + "_scale", TensorProto.FLOAT, scales.shape, scales),
                helper.make_tensor(weights + "_zero_point", TensorProto.INT8, scales.shape, [0] * len(scales)),
                numpy_helper.from_array(small, weights + "_quantized"),
            ]
        nodes += product(node, data, weights)
    replace(graph.initializer, [t for t in graph.initializer if t.name not in done] + small_tables)
    replace(graph.node, in_order(nodes, {t.name for t in [*graph.initializer, *graph.input]}))


def product(node, data, weights):
    name, whole, scale = node.name + "_quant", node.output[0] + "_output_quantized", node.name + "_quant_scales_mul"
    return [
        helper.make_node(
            "MatMulInteger",
            [data + "_quantized", weights + "_quantized", data + "_zero_point", weights + "_zero_point"], [whole], name),
        to_float(whole, whole + "_cast_output", whole + "_cast"),
        helper.make_node("Mul", [data + "_scale", weights + "_scale"], [scale + ":0"], scale),
        helper.make_node("Mul", [whole + "_cast_output", scale + ":0"], [node.output[0]], name + "_output_scale_mul"),
    ]


def in_order(nodes, known):
    """Sorts nodes so that each comes after those it needs, as onnxruntime does."""
    waiting, users, ready = {}, {}, []
    for i, node in enumerate(nodes):
        waiting[i] = sum(1 for name in node.input if name)
        if not waiting[i]:
            ready.append(i)
        for name in filter(None, node.input):
            users.setdefault(name, []).append(i)

    def provide(name):
        for i in users.get(name, []):
            waiting[i] -= 1
            if not waiting[i]:
                ready.append(i)

    for name in sorted(known):
        provide(name)
    for i in ready:  # grows while it is read
        for name in nodes[i].output:
            provide(name)
    return [nodes[i] for i in ready]


def load(source, name):
    return onnx.load(os.path.join(source, "onnx", name + ".onnx"))


def save(model, target, name):
    onnx.checker.check_model(model)
    onnx.save(model, os.path.join(target, name + ".onnx"))


def like_onnxruntime(model):
    """Adds what quantize_dynamic writes into a file besides the network."""
    model = onnx.shape_inference.infer_shapes(model)
    for table in model.graph.initializer:
        if len(table.raw_data) >= 1024:
            table.data_location = TensorProto.DEFAULT
    model.producer_name, model.producer_version = "onnx.quantize", "0.1.0"
    model.metadata_props.add(key="onnx.infer", value="onnxruntime.quant")
    return model


def main(source, target):
    for name in ("flow_lm", "mimi_decoder"):
        model = load(source, name)
        store_as_16_bits(model.graph)
        save(model, target, name + "_w16")
    model = like_onnxruntime(load(source, "flow_lm"))
    multiply_with_8_bits(model.graph)
    save(model, target, "flow_lm_int8rr")


if __name__ == "__main__":
    main(*sys.argv[1:])
