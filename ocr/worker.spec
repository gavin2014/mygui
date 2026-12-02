from pathlib import Path

from PyInstaller.utils.hooks import collect_data_files

root = Path(SPECPATH)
data = collect_data_files("rapidocr", includes=["config.yaml", "default_models.yaml"])
a = Analysis(
    [str(root / "worker.py")],
    datas=data,
    hiddenimports=["rapidocr.inference_engine.onnxruntime.main"],
)
# Screenshot OCR processes still images, so OpenCV's video codec plugin is unused.
a.binaries = [binary for binary in a.binaries if not Path(binary[0]).name.startswith("opencv_videoio_ffmpeg")]
pyz = PYZ(a.pure)
exe = EXE(pyz, a.scripts, [], exclude_binaries=True, name="ocr-worker", console=True)
coll = COLLECT(exe, a.binaries, a.datas, name="ocr-worker")

