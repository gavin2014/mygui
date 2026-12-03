use serde::{Deserialize, Serialize};
use std::{
    io::{BufRead, BufReader, Write},
    path::{Path, PathBuf},
    process::{Child, ChildStdin, Command, Stdio},
    sync::{mpsc, Arc, Mutex},
    thread,
    time::{Duration, Instant},
};
use tauri::{ipc, path::BaseDirectory, AppHandle, Manager, State};

const MAX_IMAGE_BYTES: usize = 24 * 1024 * 1024;
const IDLE_TIMEOUT: Duration = Duration::from_secs(60);

#[derive(Debug, Deserialize, Serialize)]
pub struct OcrResult {
    text: String,
    lines: usize,
    elapsed_ms: u64,
}

#[derive(Deserialize)]
#[serde(untagged)]
enum Reply {
    Success(OcrResult),
    Failure { error: String },
}

#[derive(Default)]
pub struct OcrState(Arc<Mutex<Option<Worker>>>);

struct Worker {
    child: Child,
    input: ChildStdin,
    replies: mpsc::Receiver<String>,
    last_used: Instant,
}

impl Worker {
    fn launch(app: &AppHandle) -> Result<Self, String> {
        let (mut command, models) = worker_command(app)?;
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            command.creation_flags(0x0800_0000); // CREATE_NO_WINDOW
        }
        let mut child = command
            .arg("--models")
            .arg(models)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .spawn()
            .map_err(|error| format!("无法启动本地 OCR：{error}"))?;
        let input = child.stdin.take().expect("piped OCR stdin");
        let output = child.stdout.take().expect("piped OCR stdout");
        let (sender, replies) = mpsc::channel();
        thread::spawn(move || {
            for line in BufReader::new(output).lines().map_while(Result::ok) {
                if sender.send(line).is_err() {
                    break;
                }
            }
        });
        Ok(Self {
            child,
            input,
            replies,
            last_used: Instant::now(),
        })
    }

    fn recognize(&mut self, image: &[u8]) -> Result<Reply, String> {
        self.input
            .write_all(&(image.len() as u32).to_le_bytes())
            .and_then(|_| self.input.write_all(image))
            .map_err(|error| format!("OCR 进程连接中断：{error}"))?;
        let line = self
            .replies
            .recv_timeout(Duration::from_secs(75))
            .map_err(|error| {
                match error {
                    mpsc::RecvTimeoutError::Timeout => "OCR 处理超时，请重新尝试。",
                    mpsc::RecvTimeoutError::Disconnected => "OCR 进程意外退出，请重新尝试。",
                }
                .to_owned()
            })?;
        serde_json::from_str(&line).map_err(|error| format!("无法读取 OCR 结果：{error}"))
    }
}

impl Drop for Worker {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

fn reap_idle_worker(worker: &Arc<Mutex<Option<Worker>>>, pid: u32) {
    let worker = Arc::downgrade(worker);
    thread::spawn(move || loop {
        thread::sleep(Duration::from_secs(5));
        let Some(worker) = worker.upgrade() else {
            break;
        };
        let Ok(mut slot) = worker.try_lock() else {
            continue;
        };
        let Some(active) = slot.as_ref().filter(|active| active.child.id() == pid) else {
            break;
        };
        if active.last_used.elapsed() >= IDLE_TIMEOUT {
            *slot = None;
            break;
        }
    });
}

fn worker_command(app: &AppHandle) -> Result<(Command, PathBuf), String> {
    let resolve = |path| {
        app.path()
            .resolve(path, BaseDirectory::Resource)
            .map_err(|e| e.to_string())
    };
    let packaged = resolve("ocr-worker/ocr-worker.exe")?;
    if packaged.is_file() {
        return Ok((Command::new(packaged), resolve("ocr-models")?));
    }
    if cfg!(debug_assertions) {
        let root = Path::new(env!("CARGO_MANIFEST_DIR")).parent().unwrap();
        let python = root.join(".venv").join("Scripts").join("python.exe");
        if python.is_file() {
            let mut command = Command::new(python);
            command.arg("-u").arg(root.join("ocr/worker.py"));
            return Ok((command, root.join("ocr/models")));
        }
    }
    Err("找不到 OCR 运行文件。请使用包含 OCR 的安装包，或按开发说明准备环境。".into())
}

#[tauri::command]
pub async fn run_ocr(
    app: AppHandle,
    state: State<'_, OcrState>,
    request: ipc::Request<'_>,
) -> Result<OcrResult, String> {
    let ipc::InvokeBody::Raw(bytes) = request.body() else {
        return Err("OCR 需要图片数据。".into());
    };
    if bytes.is_empty() || bytes.len() > MAX_IMAGE_BYTES {
        return Err("OCR 支持不超过 24 MB 的图片。".into());
    }
    let bytes = bytes.clone();
    let worker = Arc::clone(&state.0);
    tauri::async_runtime::spawn_blocking(move || {
        let mut slot = worker.lock().map_err(|_| "无法访问 OCR 进程。")?;
        if slot.is_none() {
            let active = Worker::launch(&app)?;
            reap_idle_worker(&worker, active.child.id());
            *slot = Some(active);
        }
        let active = slot.as_mut().unwrap();
        let reply = active.recognize(&bytes);
        active.last_used = Instant::now();
        match reply {
            Ok(Reply::Success(result)) => Ok(result),
            Ok(Reply::Failure { error }) => Err(format!("无法识别图片：{error}")),
            Err(error) => {
                *slot = None;
                Err(error)
            }
        }
    })
    .await
    .map_err(|error| error.to_string())?
}
