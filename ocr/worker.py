import argparse
import json
import os
import struct
import sys
import time
from pathlib import Path

MAX_IMAGE_BYTES = 24 * 1024 * 1024


def make_engine(model_dir):
    import cv2
    from rapidocr import ModelType, OCRVersion, RapidOCR

    cv2.setNumThreads(min(os.cpu_count() or 1, 2))
    detection = model_dir / "PP-OCRv6_det_tiny.onnx"
    recognition = model_dir / "PP-OCRv6_rec_tiny.onnx"
    if not detection.is_file() or not recognition.is_file():
        raise FileNotFoundError("Missing PP-OCRv6 Tiny detection or recognition model")

    return RapidOCR(params={
        "Global.log_level": "error",
        "Global.use_cls": False,
        "Global.max_side_len": 2560,
        "EngineConfig.onnxruntime.intra_op_num_threads": min(os.cpu_count() or 1, 4),
        "EngineConfig.onnxruntime.inter_op_num_threads": 1,
        "Det.ocr_version": OCRVersion.PPOCRV6,
        "Det.model_type": ModelType.TINY,
        "Det.model_path": str(detection),
        "Rec.ocr_version": OCRVersion.PPOCRV6,
        "Rec.model_type": ModelType.TINY,
        "Rec.model_path": str(recognition),
    })


def serve(model_dir):
    protocol_output = sys.stdout.buffer
    sys.stdout = sys.stderr
    incoming = sys.stdin.buffer
    engine = None

    while length_bytes := incoming.read(4):
        if len(length_bytes) != 4:
            raise EOFError("Incomplete request length")
        size = struct.unpack("<I", length_bytes)[0]
        if not 0 < size <= MAX_IMAGE_BYTES:
            raise ValueError("Invalid image byte length")
        image = incoming.read(size)
        if len(image) != size:
            raise EOFError("Incomplete image")

        try:
            start = time.perf_counter()
            if engine is None:
                engine = make_engine(model_dir)
            result = engine(image)
            texts = result.txts if result.txts is not None else ()
            response = {
                "text": "\n".join(texts),
                "lines": len(texts),
                "elapsed_ms": round((time.perf_counter() - start) * 1000),
            }
        except Exception as error:
            response = {"error": str(error) or type(error).__name__}
        finally:
            del image
        protocol_output.write((json.dumps(response, ensure_ascii=False) + "\n").encode("utf-8"))
        protocol_output.flush()


def main():
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    parser = argparse.ArgumentParser()
    parser.add_argument("--models", type=Path, required=True)
    args = parser.parse_args()
    serve(args.models)


if __name__ == "__main__":
    main()
