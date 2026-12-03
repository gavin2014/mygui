# 随手台

随手台是一个 Windows 桌面工具。按 `Alt+X` 呼出面板，输入或粘贴内容后选择推荐操作。按 `F3` 将剪贴板里的图片或文字置顶，按 `Esc` 取消贴图。按 `Ctrl+Shift+A` 截取鼠标所在显示器的区域，拖动选区后松开即可复制，`Esc` 或右键取消。三个全局快捷键都可以在设置里修改。

- `↑` / `↓` 选择操作，`Enter` 执行，`Shift+Enter` 在输入框换行。编辑多行文本时，可用 `Alt+↑` / `Alt+↓` 选择操作。
- 输入 `2*(3+4)` 或 `0.1+0.2` 会推荐计算器，支持加减乘除、小数、括号以及 `×`、`÷`。
- 本地工具包括 JSON 格式化、秒级和毫秒级时间戳转日期、Base64、URL、十六进制解码。「所有工具」提供 AES-GCM 解密，输入为 Base64 编码的密文和末尾的 16 字节认证标签，并单独填写十六进制密钥和 12 字节 IV。
- 粘贴或选择图片后，可用 PP-OCRv6 Tiny 在本机提取文字，再复制或继续处理。首次执行会加载模型，连续识别复用进程，空闲约 60 秒后释放 OCR 内存。
- 翻译默认使用 MyMemory 的免费在线服务，无需密钥，支持中、英、日、韩语文本，免费额度由服务商提供。点击翻译后才会发送文字。设置中也可改用自定义 OpenAI 兼容接口，密钥仅保留在本次运行的内存里。
- 贴图支持拖动，同时显示一张；剪贴板有新内容时，再按贴图快捷键会替换当前贴图。从托盘菜单可退出程序。

## 开发

需要 Windows x64、Node.js 20.19+ 或 22.12+、Rust 1.92+ 的 MSVC 工具链、Visual Studio C++ Build Tools、WebView2 和 `uv`。以下命令在 PowerShell 7 和项目根目录中运行。

```powershell
$env:Path = "$env:USERPROFILE\.cargo\bin;$env:Path"
npm ci
uv venv --python 3.12
uv pip sync ocr/requirements.txt
.\scripts\setup-models.ps1
npm run tauri -- dev
```

## 安装包

```powershell
.\scripts\build.ps1
```

构建脚本校验并准备固定版本的 OCR 权重，将 OCR 进程和 Python 运行库打包，然后生成 `src-tauri/target/release/bundle/nsis/` 里的 Windows x64 安装程序。安装后，本地工具和 OCR 可以离线运行，无需单独安装 Python。

UI 使用 Tauri 2、Vue 3 和 TypeScript。Rust 负责全局快捷键、剪贴板、窗口和翻译请求。主面板常驻，贴图和截图窗口按需创建并在关闭后销毁。OCR 通过标准输入输出与 Python 进程通信，使用 RapidOCR 3.10.0、ONNX Runtime CPU 和 PP-OCRv6 Tiny 的检测及识别权重。

## 版本更新

在「设置 → 版本更新」查看当前版本并检查公开的 GitHub Releases，无需登录或配置令牌。发现更新后，点击「下载并安装」即可验证签名并启动安装。应用只安装比当前版本更新的正式 Windows x64 版本。

发布新版本前同步更新 `package.json`、`package-lock.json`、`src-tauri/Cargo.toml` 和 `src-tauri/tauri.conf.json` 的版本号，并由 Cargo 更新 `src-tauri/Cargo.lock`。使用与应用内公钥匹配的签名私钥。脚本可读取 `TAURI_SIGNING_PRIVATE_KEY` 或 `TAURI_SIGNING_PRIVATE_KEY_PATH`，受口令保护的私钥还需设置 `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`。当前构建机也可使用 `%LOCALAPPDATA%\mygui-release-signing` 下由当前 Windows 用户保护的签名凭据。后续发行需要保留同一签名密钥。

```powershell
.\scripts\release.ps1
```

从 `src-tauri/target/github-release/v<版本号>/` 取出 `mygui-windows-x64-setup.exe` 和 `mygui-windows-x64-setup.exe.sig`，一起上传到同仓库的正式 GitHub Release。使用 `v<版本号>` 标签并将该 Release 设为最新版本。签名与版本号绑定。打包脚本只生成本地资产，发布流程可用 GitHub 网页或已授权的 `gh release create` 完成。

