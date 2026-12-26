# /// script
# dependencies = ["numpy", "h5py"]
# ///
"""Rebuild the embedded YAMNet subset. Only needed when updating weights.
uv run pack.py /path/to/yamnet.h5
"""
import hashlib
from pathlib import Path
import sys
import h5py
import numpy as np

# https://storage.googleapis.com/audioset/yamnet.h5
source = Path(sys.argv[1])
if hashlib.sha256(source.read_bytes()).hexdigest() != "13c3308955bbfaef262f175ac9c40e47b134573a93984f009220dd7cc12a1744":
    raise ValueError("Unexpected YAMNet weights")

# Official AudioSet indices, grouped in the order used by classify().
indices = [13, 14, 15, 16, 17, 18, 11, 19, 20, 58, 62, 39, 8, 6, 9]

def pack(weights, bias):
    # Per-output channel symmetric quantization, decoded once by Go.
    matrix = weights.reshape(-1, bias.size)
    scale = np.max(np.abs(matrix), axis=0) / 127
    scale[scale == 0] = 1
    out.write(scale.astype("<f4").tobytes())
    out.write(bias.astype("<f4").tobytes())
    out.write(np.rint(matrix / scale).astype("i1").tobytes())

with h5py.File(source) as model, Path(__file__).with_name("yamnet.bin").open("wb") as out:
    for layer in range(1, 15):
        for kind in (["conv"] if layer == 1 else ["depthwise_conv", "pointwise_conv"]):
            key = f"layer{layer}/{kind}"
            kernel = "depthwise_kernel" if kind == "depthwise_conv" else "kernel"
            w = model[f"{key}/{key}/{kernel}:0"][:]
            bn = model[f"{key}/bn/{key}/bn"]
            scale = 1 / np.sqrt(bn["moving_variance:0"][:] + 1e-4)
            bias = bn["beta:0"][:] - bn["moving_mean:0"][:] * scale
            pack(w.reshape(-1, bias.size) * scale, bias)
    pack(model["logits/logits/kernel:0"][:][:, indices], model["logits/logits/bias:0"][:][indices])
