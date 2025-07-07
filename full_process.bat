@echo off
chcp 65001 >nul
echo.
echo ========================================
echo      SQL文件处理完整工作流程
echo ========================================
echo.
echo 工作流程：
echo   1. 提取压缩文件中的SQL文件
echo   2. 去重处理（移动唯一文件）
echo   3. 按表名特征分类
echo   4. 清理无效文件（0KB文件和无INSERT语句的文件）
echo.

REM 检查Go是否已安装
go version >nul 2>&1
if errorlevel 1 (
    echo 错误: 未找到Go语言环境！
    echo 请先安装Go语言: https://golang.org/dl/
    pause
    exit /b 1
)

echo ========================================
echo 步骤1: 提取SQL文件
echo ========================================
echo.

REM 检查是否有压缩文件
set /a archivecount=0
for %%f in (*.zip *.gz *.tar.gz *.7z) do (
    if exist "%%f" set /a archivecount+=1
)

if %archivecount%==0 (
    echo 未发现压缩文件，跳过提取步骤
    goto dedup
)

echo 发现 %archivecount% 个压缩文件，开始提取...

REM 编译提取工具
if not exist "extract_sql.exe" (
    echo 编译提取工具...
    go build -o extract_sql.exe extract_sql.go
    if errorlevel 1 (
        echo 编译提取工具失败！
        pause
        exit /b 1
    )
)

REM 运行提取工具
extract_sql.exe .

:dedup
echo.
echo ========================================
echo 步骤2: 去重处理
echo ========================================
echo.

REM 检查sqls目录
if not exist "sqls" (
    echo 错误: sqls目录不存在！
    echo 请确保有SQL文件需要处理
    pause
    exit /b 1
)

for /f %%i in ('dir /b "sqls\*.sql" 2^>nul ^| find /c /v ""') do set sqlcount=%%i
if %sqlcount%==0 (
    echo sqls目录中没有SQL文件！
    pause
    exit /b 1
)

echo 发现 %sqlcount% 个SQL文件，开始去重...

REM 编译去重工具
if not exist "deduplicate_sql.exe" (
    echo 编译去重工具...
    go build -o deduplicate_sql.exe deduplicate_sql.go
    if errorlevel 1 (
        echo 编译去重工具失败！
        pause
        exit /b 1
    )
)

REM 运行去重工具
deduplicate_sql.exe

echo.
echo ========================================
echo 步骤3: 分类处理
echo ========================================
echo.

REM 检查sqls_only目录
if not exist "sqls_only" (
    echo 错误: sqls_only目录不存在！
    echo 去重步骤可能失败
    pause
    exit /b 1
)

for /f %%i in ('dir /b "sqls_only\*.sql" 2^>nul ^| find /c /v ""') do set uniquecount=%%i
if %uniquecount%==0 (
    echo sqls_only目录中没有SQL文件！
    pause
    exit /b 1
)

echo 发现 %uniquecount% 个唯一SQL文件，开始分类...

REM 编译分类工具
if not exist "classify_sql.exe" (
    echo 编译分类工具...
    go build -o classify_sql.exe classify_sql.go
    if errorlevel 1 (
        echo 编译分类工具失败！
        pause
        exit /b 1
    )
)

REM 运行分类工具
classify_sql.exe

echo.
echo ========================================
echo 步骤4: 清理无效文件
echo ========================================
echo.

REM 检查分类目录
if not exist "sqls_classified" (
    echo 错误: sqls_classified目录不存在！
    echo 分类步骤可能失败
    pause
    exit /b 1
)

echo 开始清理0KB文件和无INSERT语句的文件...

REM 编译清理工具
if not exist "cleanup_sql.exe" (
    echo 编译清理工具...
    go build -o cleanup_sql.exe cleanup_sql.go
    if errorlevel 1 (
        echo 编译清理工具失败！
        pause
        exit /b 1
    )
)

REM 运行清理工具
cleanup_sql.exe

echo.
echo ========================================
echo 处理完成！
echo ========================================
echo.
echo 最终结果：
echo   - 原始压缩文件SQL: sqls/ (重复文件保留)
echo   - 去重后分类结果: sqls_classified/
echo     ├── 结算老/
echo     ├── 结算/
echo     ├── 区块链/
echo     ├── 商城v3/
echo     ├── 商城v5/
echo     ├── 钱包/
echo     └── 其他/
echo.
echo 日志文件：
echo   - 提取日志: extraction.log
echo   - 去重日志: dedup.log
echo   - 分类日志: classify.log
echo   - 清理日志: cleanup.log
echo.
echo 缓存文件：
echo   - 提取缓存: .processed_files.cache
echo   - 去重缓存: .dedup_cache
echo.
pause 