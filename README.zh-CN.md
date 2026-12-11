<div align="center">

# ClipSlate（随手台）

**按一下 `Alt + X`，就地处理手边的文字和图片。**

一款面向 Windows 的键盘优先命令面板，集成离线 OCR、区域截图、剪贴板贴图、翻译和开发工具。粘贴内容即可看到推荐操作。

[![下载 Windows x64 安装包](https://img.shields.io/badge/下载-Windows%20x64-0f766e?style=for-the-badge&logo=windows&logoColor=white)](https://github.com/gavin2014/mygui/releases/latest/download/mygui-windows-x64-setup.exe)
[![GitHub Stars](https://img.shields.io/github/stars/gavin2014/mygui?style=for-the-badge&logo=github&color=d97706)](https://github.com/gavin2014/mygui/stargazers)
[![MIT License](https://img.shields.io/badge/License-MIT-2563eb?style=for-the-badge)](LICENSE)

[English](README.md) · **简体中文**

<img src="docs/images/command-palette.png" width="800" alt="随手台在深色半透明命令面板里格式化 JSON，并提供复制按钮">

</div>

## 打开就能用

从 [GitHub Releases](https://github.com/gavin2014/mygui/releases/latest) 下载并运行 `mygui-windows-x64-setup.exe`。安装包包含离线 OCR 所需的模型和运行时。

| 默认快捷键 | 操作 |
| :--- | :--- |
| `Alt + X` | 呼出半透明命令面板。输入或粘贴后，用 `↑` / `↓` 选择操作，按 `Enter` 执行。 |
| `Ctrl + Shift + A` | 截取鼠标所在屏幕的选区，松开鼠标即复制到剪贴板。 |
| `F3` | 将剪贴板中的图片或文字钉在最前面，可拖动，按 `Esc` 取消。 |

三个全局快捷键都可在设置中修改。在面板里按 `Shift + Enter` 换行，多行输入时用 `Alt + ↑` / `Alt + ↓` 选择操作。

## 一个输入框，按内容推荐工具

| 输入 | 能做什么 |
| :--- | :--- |
| `{"name":"mygui","platform":"Windows"}` | 校验并格式化 JSON，结果可直接复制。 |
| `1735689600` 或 13 位时间戳 | 同时查看本地日期时间和 UTC。 |
| `aGVsbG8=`、`%E4%BD%A0` 或 `0x4869` | 解码 Base64、URL 百分号编码或十六进制。 |
| `0.1 + 0.2` 或 `2 × (3 + 4)` | 用十进制计算器处理四则运算和括号。 |
| `https://example.com` 或 `example.com` | 生成可直接扫描的二维码。 |
| 剪贴板里的图片 | 图片含二维码时优先解析，也支持用 PP-OCRv6 Tiny 在本机提取文字。 |
| 一段自然语言 | 默认用 MyMemory 翻译，有免费额度，无需 API 密钥。也可配置 OpenAI 兼容接口。 |

「所有工具」还提供 AES-GCM 解密，适用于已知密钥和 IV 的数据。输入为 Base64 编码的密文及其末尾的 16 字节认证标签。

## 本机处理与版本更新

截图、贴图、OCR、计算和文本转换都在本机执行。主动运行翻译时，应用会把文本发送给所选服务。在「设置 → 版本更新」可以直接检查公开的 GitHub Releases，无需登录。点击「下载并安装」后，应用验证版本签名再启动安装。

勾选「自动更新」并保存后，随手台会立即检查一次，之后每两小时检查。发现更高的正式版本时，应用会自动下载、验证签名、安装并重新启动。

主面板保持待命，截图和贴图窗口按需创建。OCR 通过 RapidOCR 和 ONNX Runtime 在 CPU 上运行，首次识别时加载模型，空闲约 60 秒后释放 OCR 进程。

## 从源码运行

使用 Windows x64、PowerShell 7、Node.js 20.19+ 或 22.12+、Rust 1.92+ MSVC 工具链、Visual Studio C++ Build Tools、WebView2 和 `uv`。

```powershell
$env:Path = "$env:USERPROFILE\.cargo\bin;$env:Path"
npm ci
uv venv --python 3.12
uv pip sync ocr/requirements.txt
.\scripts\setup-models.ps1
npm run tauri -- dev
```

界面基于 **Tauri 2、Vue 3 和 TypeScript**，**Rust** 负责全局快捷键、剪贴板、窗口和网络请求。**Python** OCR 进程通过标准输入输出与应用通信。

在项目根目录运行 `.\scripts\build.ps1` 生成带 OCR 的 NSIS 安装包，产物位于 `src-tauri/target/release/bundle/nsis/`。

<details>
<summary>维护者发行流程</summary>

同步 `package.json`、`package-lock.json`、`src-tauri/Cargo.toml` 和 `src-tauri/tauri.conf.json` 的版本号，由 Cargo 更新 `src-tauri/Cargo.lock`。使用与应用内公钥匹配的签名私钥，设置 `TAURI_SIGNING_PRIVATE_KEY` 或 `TAURI_SIGNING_PRIVATE_KEY_PATH`。受口令保护的私钥还需要 `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`。本机也可使用 `%LOCALAPPDATA%\mygui-release-signing` 中已有的 Windows 保护凭据。

运行 `.\scripts\release.ps1`，将 `src-tauri/target/github-release/v<版本号>/` 中的 `mygui-windows-x64-setup.exe` 和 `mygui-windows-x64-setup.exe.sig` 上传到标签为 `v<版本号>` 的正式 Release，并设为最新版本。后续发行须继续使用同一签名密钥。

</details>

## 参与项目

欢迎提交复现步骤清晰的反馈和改进提案。如果随手台帮你少切了几个窗口，欢迎在 GitHub 给项目点一颗 Star。 [反馈与建议](https://github.com/gavin2014/mygui/issues) · [打开 GitHub 仓库](https://github.com/gavin2014/mygui)

项目源码采用 [MIT 协议](LICENSE)。第三方依赖和 OCR 模型遵循各自的许可证。
