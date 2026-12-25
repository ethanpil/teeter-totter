"""Writes the tiny models used by the tests. Needs: pip install onnx"""
import os

import onnx
from onnx import TensorProto as T, helper as h

here = os.path.dirname(os.path.abspath(__file__))


def save(name, graph, **metadata):
    m = h.make_model(graph, ir_version=8, opset_imports=[h.make_opsetid("", 17)])
    h.set_model_props(m, metadata)
    onnx.checker.check_model(m)
    onnx.save(m, os.path.join(here, name))


def value(name, type, shape):
    return h.make_tensor_value_info(name, type, shape)


# A miniature step-by-step model: appends x to a half-precision cache, counts the
# steps in a tensor of fixed size and returns the sum of the whole cache.
save(
    "steps.onnx",
    h.make_graph(
        [
            h.make_node("Cast", ["x"], ["half"], to=T.FLOAT16),
            h.make_node("Concat", ["past", "half"], ["present"], axis=2),
            h.make_node("Shape", ["x"], ["n"], start=2, end=3),
            h.make_node("Add", ["past_count", "n"], ["present_count"]),
            h.make_node("Cast", ["present"], ["wide"], to=T.FLOAT),
            h.make_node("ReduceSum", ["wide"], ["sum"], keepdims=0),
        ],
        "steps",
        [
            value("x", T.FLOAT, [1, 1, "n", 2]),
            value("past", T.FLOAT16, ["batch", 1, "past_len", 2]),
            value("past_count", T.INT64, [1]),
            value("unused weight", T.FLOAT, [2]),
        ],
        [
            value("sum", T.FLOAT, []),
            value("present", T.FLOAT16, ["batch", 1, "total_len", 2]),
            value("present_count", T.INT64, [1]),
        ],
        [h.make_tensor("unused weight", T.FLOAT, [2], [1.0, 2.0])],
    ),
    language="en",
    note="Grüße 你好",
)

# Counts to n one by one, to test stopping a run.
save(
    "count.onnx",
    h.make_graph(
        [
            h.make_node("Constant", [], ["yes"], value=h.make_tensor("", T.BOOL, [], [True])),
            h.make_node("Constant", [], ["zero"], value=h.make_tensor("", T.FLOAT, [1], [0.0])),
            h.make_node(
                "Loop",
                ["n", "yes", "zero"],
                ["total"],
                body=h.make_graph(
                    [
                        h.make_node("Constant", [], ["one"], value=h.make_tensor("", T.FLOAT, [1], [1.0])),
                        h.make_node("Add", ["sum_in", "one"], ["sum_out"]),
                        h.make_node("Identity", ["go_in"], ["go_out"]),
                    ],
                    "body",
                    [value("i", T.INT64, []), value("go_in", T.BOOL, []), value("sum_in", T.FLOAT, [1])],
                    [value("go_out", T.BOOL, []), value("sum_out", T.FLOAT, [1])],
                ),
            ),
        ],
        "count",
        [value("n", T.INT64, [])],
        [value("total", T.FLOAT, [1])],
    ),
)
