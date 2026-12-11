<div align="center">

# ClipSlate

**Press `Alt + X` to work with the text or image at hand.**

A keyboard-first command palette for Windows with offline OCR, screen capture, clipboard pinning, translation, and developer tools. Paste content and pick a suggested action.

[![Download the Windows x64 installer](https://img.shields.io/badge/Download-Windows%20x64-0f766e?style=for-the-badge&logo=windows&logoColor=white)](https://github.com/gavin2014/mygui/releases/latest/download/mygui-windows-x64-setup.exe)
[![GitHub Stars](https://img.shields.io/github/stars/gavin2014/mygui?style=for-the-badge&logo=github&color=d97706)](https://github.com/gavin2014/mygui/stargazers)
[![MIT License](https://img.shields.io/badge/License-MIT-2563eb?style=for-the-badge)](LICENSE)

**English** · [简体中文](README.zh-CN.md)

<img src="docs/images/command-palette.png" width="800" alt="ClipSlate formatting JSON in its translucent command palette">

</div>

## Quick start

Download and run `mygui-windows-x64-setup.exe` from [GitHub Releases](https://github.com/gavin2014/mygui/releases/latest). The installer includes the models and runtime for offline OCR. The current app UI is in Simplified Chinese.

| Default shortcut | Action |
| :--- | :--- |
| `Alt + X` | Open the translucent command palette. Type or paste, use `↑` / `↓` to select an action, then press `Enter`. |
| `Ctrl + Shift + A` | Capture a region on the screen under the pointer. Release the mouse to copy it to the clipboard. |
| `F3` | Pin clipboard text or an image in a draggable, always-on-top window. Press `Esc` to dismiss it. |

All three global shortcuts are configurable in Settings (设置). In the palette, press `Shift + Enter` for a new line. Use `Alt + ↑` / `Alt + ↓` to select an action while editing multiline input.

## Tools appear as you type

| Try pasting | Suggested action |
| :--- | :--- |
| `{"name":"mygui","platform":"Windows"}` | Validate and format JSON, then copy the result. |
| `1735689600` or a 13-digit timestamp | Convert a Unix timestamp to local time and UTC. |
| `aGVsbG8=`, `%E4%BD%A0`, or `0x4869` | Decode Base64, URL percent-encoding, or hexadecimal text. |
| `0.1 + 0.2` or `2 × (3 + 4)` | Evaluate arithmetic with a decimal calculator. |
| `https://example.com` or `example.com` | Generate a scannable QR code. |
| An image from your clipboard | Detect a QR code first when present, or extract text on-device with PP-OCRv6 Tiny. |
| A sentence in another language | Translate with MyMemory's free quota, which requires no API key, or a custom OpenAI-compatible endpoint. |

All Tools (所有工具) also includes AES-GCM decryption for data you have the key and IV for. Provide the Base64-encoded ciphertext with its 16-byte authentication tag appended.

## Local processing and updates

Enable **Automatic updates** (自动更新) in Version Updates and save your settings to check immediately and every two hours while the app is running. When a newer stable release is available, the app downloads it, verifies the signature, installs it, and restarts.

Screen capture, clipboard pinning, OCR, arithmetic, and text conversions run locally. The app sends text to the selected translation service when you run a translation. Open Settings → Version Updates (设置 → 版本更新) to check public GitHub Releases without signing in. The app verifies the version-bound signature before it starts the installer.

The command palette stays ready in the background. Capture and pin windows open on demand. OCR runs on the CPU with RapidOCR and ONNX Runtime. The worker loads its models on first use and shuts down after about 60 seconds idle.

## Develop locally

You need Windows x64, PowerShell 7, Node.js 20.19+ or 22.12+, Rust 1.92+ with the MSVC toolchain, Visual Studio C++ Build Tools, WebView2, and `uv`.

```powershell
$env:Path = "$env:USERPROFILE\.cargo\bin;$env:Path"
npm ci
uv venv --python 3.12
uv pip sync ocr/requirements.txt
.\scripts\setup-models.ps1
npm run tauri -- dev
```

The interface uses **Tauri 2, Vue 3, and TypeScript**. **Rust** handles global shortcuts, the clipboard, windows, and networking. The **Python** OCR worker communicates with the app over standard input and output.

Run `.\scripts\build.ps1` from the project root to build the Windows NSIS installer with OCR. Find the output in `src-tauri/target/release/bundle/nsis/`.

<details>
<summary>Release process for maintainers</summary>

Sync the version in `package.json`, `package-lock.json`, `src-tauri/Cargo.toml`, and `src-tauri/tauri.conf.json`, then let Cargo update `src-tauri/Cargo.lock`. Set `TAURI_SIGNING_PRIVATE_KEY` or `TAURI_SIGNING_PRIVATE_KEY_PATH` to the private key matching the app's public key. Set `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` for a protected key. The script can also use existing Windows-protected signing credentials from `%LOCALAPPDATA%\mygui-release-signing`.

Run `.\scripts\release.ps1`. Upload `mygui-windows-x64-setup.exe` and `mygui-windows-x64-setup.exe.sig` from `src-tauri/target/github-release/v<version>/` to a stable Release tagged `v<version>` and mark it as latest. Keep using the same signing key for future releases.

</details>

## Get involved

Bug reports with steps to reproduce and suggestions for everyday workflows are welcome. If ClipSlate saves you a few window switches, consider giving it a Star. [Report an issue](https://github.com/gavin2014/mygui/issues) · [Open the GitHub repository](https://github.com/gavin2014/mygui)

The project source is available under the [MIT License](LICENSE). Third-party dependencies and OCR models are covered by their own licenses.
