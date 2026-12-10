@echo off
setlocal EnableExtensions

rem Download a Java 22 runtime beside this script on first use.
for %%I in ("%~dp0.") do set "SERVER_DIR=%%~fI"
set "JAR_NAME=deepright-1.0.jar"
set "JAVA_EXE_NAME=java.exe"
set "JAVA_JAR_PATTERN=*%JAR_NAME%*"
set "JAR_PATH=%SERVER_DIR%\%JAR_NAME%"
if not exist "%JAR_PATH%" set "JAR_PATH=%SERVER_DIR%\target\%JAR_NAME%"
set "JAVA_RUNTIME_DIR=%SERVER_DIR%\java-runtime"
set "JAVA_EXE=%JAVA_RUNTIME_DIR%\bin\java.exe"
set "LOG_DIR=%SERVER_DIR%\logs"
set "LOG_FILE=%LOG_DIR%\deepright-server.log"

if not exist "%JAR_PATH%" (
  echo 错误: 找不到 JAR: %JAR_PATH% 1>&2
  exit /b 1
)

if not defined JVM_OPTS set "JVM_OPTS=-Xms3g -Xmx3g -XX:+UseG1GC"
set "REQUESTED_PORT="
for %%A in (%*) do call :capture_requested_port "%%~A"
set "JAVA_PORT_PATTERN="
if defined REQUESTED_PORT set "JAVA_PORT_PATTERN=*--chat.http.port=%REQUESTED_PORT%*"
set "JAVA_HOME=%JAVA_RUNTIME_DIR%"
set "PATH=%JAVA_HOME%\bin;%PATH%"
set "LOGGING_FILE_NAME=%LOG_DIR%\application.log"
set "LOGGING_FILE_ERROR=%LOG_DIR%\error.log"

call :validate_runtime "%JAVA_RUNTIME_DIR%"
if errorlevel 1 (
  call :prepare_runtime
  if errorlevel 1 exit /b 1
  call :validate_runtime "%JAVA_RUNTIME_DIR%"
  if errorlevel 1 (
    echo 错误: Java 运行时安装后仍然无法运行。 1>&2
    exit /b 1
  )
)

set "RUNNING_PID="
for /f %%P in ('powershell.exe -NoProfile -Command "$processes=Get-CimInstance Win32_Process; foreach ($process in $processes) { if ($process.Name -eq $env:JAVA_EXE_NAME -and $process.CommandLine -like $env:JAVA_JAR_PATTERN -and (-not $env:JAVA_PORT_PATTERN -or $process.CommandLine -like $env:JAVA_PORT_PATTERN)) { $process.ProcessId } }" 2^>nul') do set "RUNNING_PID=%%P"
if defined RUNNING_PID (
  echo 警告: %JAR_NAME% 已经在运行中 ^(PID: %RUNNING_PID%^)，请先停止它！
  exit /b 1
)

if not exist "%LOG_DIR%" mkdir "%LOG_DIR%"
echo 服务目录: %SERVER_DIR%
if defined CHAT_HTTP_HOST (
  echo 服务地址主机: %CHAT_HTTP_HOST%
) else (
  echo 服务地址主机: 未通过环境变量指定（使用服务端配置文件默认值）
)
set "EFFECTIVE_HTTP_PORT=%REQUESTED_PORT%"
if not defined EFFECTIVE_HTTP_PORT set "EFFECTIVE_HTTP_PORT=%CHAT_HTTP_PORT%"
if defined EFFECTIVE_HTTP_PORT (
  call :log_port "服务端口" "%EFFECTIVE_HTTP_PORT%"
) else (
  echo 服务端口: 未通过环境变量或启动参数指定（使用服务端配置文件默认值，未检测端口状态）
)
if defined REDIS_DATA_PORT (
  call :log_port "Redis 数据端口" "%REDIS_DATA_PORT%"
) else (
  echo Redis 数据端口: 未通过环境变量指定（使用服务端配置文件默认值，未检测端口状态）
)
if defined REDIS_EVENT_PORT (
  call :log_port "Redis 事件端口" "%REDIS_EVENT_PORT%"
) else (
  echo Redis 事件端口: 未通过环境变量指定（使用服务端配置文件默认值，未检测端口状态）
)
echo Java 运行时路径: %JAVA_EXE%
echo Java 版本:
"%JAVA_EXE%" -version
echo 正在启动 %JAR_NAME%，JVM 参数: %JVM_OPTS%

start "" /B "%JAVA_EXE%" %JVM_OPTS% -jar "%JAR_PATH%" %* >> "%LOG_FILE%" 2>&1
timeout /t 2 /nobreak >nul
set "NEW_PID="
for /f %%P in ('powershell.exe -NoProfile -Command "$processes=Get-CimInstance Win32_Process; foreach ($process in $processes) { if ($process.Name -eq $env:JAVA_EXE_NAME -and $process.CommandLine -like $env:JAVA_JAR_PATTERN -and (-not $env:JAVA_PORT_PATTERN -or $process.CommandLine -like $env:JAVA_PORT_PATTERN)) { $process.ProcessId } }" 2^>nul') do set "NEW_PID=%%P"
if defined NEW_PID (
  echo 启动成功！PID 进程号为: %NEW_PID%
  echo 日志文件: %LOG_FILE%
  exit /b 0
)

echo 启动失败，请检查日志: %LOG_FILE% 1>&2
if exist "%LOG_FILE%" powershell.exe -NoProfile -Command "Get-Content -LiteralPath $env:LOG_FILE -Tail 40"
exit /b 1

:get_port_state
set "CHECK_PORT=%~1"
set "PORT_STATE=无法检测"
for /f "usebackq delims=" %%S in (`powershell.exe -NoProfile -Command "$p=[int]$env:CHECK_PORT; if (Get-NetTCPConnection -State Listen -LocalPort $p -ErrorAction SilentlyContinue) { 'occupied' } else { 'available' }" 2^>nul`) do set "PORT_STATE=%%S"
if /I "%PORT_STATE%"=="occupied" set "PORT_STATE=已被占用"
if /I "%PORT_STATE%"=="available" set "PORT_STATE=可用"
exit /b 0

:log_port
call :get_port_state "%~2"
echo %~1: %~2（%PORT_STATE%）
exit /b 0

:validate_runtime
set "CHECK_RUNTIME=%~1"
if not exist "%CHECK_RUNTIME%\bin\java.exe" exit /b 1
if not exist "%CHECK_RUNTIME%\lib\modules" exit /b 1
if not exist "%CHECK_RUNTIME%\release" exit /b 1
if not exist "%CHECK_RUNTIME%\.deepright-runtime-files" exit /b 1
set "RUNTIME_MANIFEST_ENTRY="
for /f "usebackq delims=" %%F in ("%CHECK_RUNTIME%\.deepright-runtime-files") do set "RUNTIME_MANIFEST_ENTRY=%%F"
if not defined RUNTIME_MANIFEST_ENTRY exit /b 1
for /f "usebackq delims=" %%F in ("%CHECK_RUNTIME%\.deepright-runtime-files") do if not exist "%CHECK_RUNTIME%\%%F" exit /b 1
"%CHECK_RUNTIME%\bin\java.exe" -version 2>&1 | findstr /B /C:"openjdk version" /C:"java version" | findstr /C:"22" >nul
exit /b %errorlevel%

:prepare_runtime
set "WINDOWS_ARCH=%PROCESSOR_ARCHITECTURE%"
if defined PROCESSOR_ARCHITEW6432 set "WINDOWS_ARCH=%PROCESSOR_ARCHITEW6432%"
if /I not "%WINDOWS_ARCH%"=="AMD64" if /I not "%WINDOWS_ARCH%"=="ARM64" (
  echo 错误: 当前 Windows 架构 %WINDOWS_ARCH% 不受支持，仅提供 x64 Java 22 运行时。 1>&2
  exit /b 1
)
if /I "%WINDOWS_ARCH%"=="ARM64" echo 检测到 Windows ARM64，将使用系统 x64 模拟运行 Java 22 x64。

set "DOWNLOAD_LOCK_DIR=%SERVER_DIR%\.java-runtime-download.lock"
mkdir "%DOWNLOAD_LOCK_DIR%" 2>nul
if errorlevel 1 (
  echo 检测到另一个进程正在准备 Java 运行时，等待其完成...
  for /l %%W in (1,1,150) do (
    call :validate_runtime "%JAVA_RUNTIME_DIR%"
    if not errorlevel 1 exit /b 0
    timeout /t 2 /nobreak >nul
  )
  echo 错误: 等待其他进程准备 Java 运行时超时。 1>&2
  exit /b 1
)
call :validate_runtime "%JAVA_RUNTIME_DIR%"
if not errorlevel 1 (
  rmdir "%DOWNLOAD_LOCK_DIR%" 2>nul
  exit /b 0
)

set "OFFICIAL_URL=https://github.com/adoptium/temurin22-binaries/releases/download/jdk-22.0.2+9/OpenJDK22U-jre_x64_windows_hotspot_22.0.2_9.zip"
set "OFFICIAL_SHA256=70a6d5a057707f7b77d42bbb18b8f434a6d9f7e85c0d9a7914bb7200502d11a7"
set "MIRROR_URL=https://repo.huaweicloud.com/openjdk/22/openjdk-22_windows-x64_bin.zip"
set "MIRROR_SHA256=8f5138fecb53c08c20abd4fa6812f9400051f3852582a2142ffda0dff73a5824"
set "RUNTIME_TMP=%SERVER_DIR%\.java-runtime.tmp.%RANDOM%-%RANDOM%"
set "EXTRACT_DIR=%RUNTIME_TMP%\extracted"
set "RUNTIME_ARCHIVE=%RUNTIME_TMP%\runtime.zip"
set "STAGED_RUNTIME=%RUNTIME_TMP%\java-runtime"
set "EXTRACTED_ROOT="

mkdir "%EXTRACT_DIR%" 2>nul
if errorlevel 1 (
  echo 错误: 无法在 %SERVER_DIR% 创建临时目录，请检查目录权限。 1>&2
  goto prepare_runtime_failed
)

echo 正在从 Adoptium 官方源下载 Java 22 JRE，下载进度如下:
call :download_and_verify "%OFFICIAL_URL%" "%OFFICIAL_SHA256%" "%RUNTIME_ARCHIVE%"
if errorlevel 1 (
  echo 官方源下载失败或校验不通过，切换到华为云 OpenJDK 22 镜像源...
  call :download_and_verify "%MIRROR_URL%" "%MIRROR_SHA256%" "%RUNTIME_ARCHIVE%"
  if errorlevel 1 goto prepare_runtime_failed
  set "RUNTIME_SOURCE=mirror"
) else (
  set "RUNTIME_SOURCE=official"
)

echo 正在解压 Java 运行时...
set "DOWNLOAD_FILE=%RUNTIME_ARCHIVE%"
set "EXTRACT_TARGET=%EXTRACT_DIR%"
powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Stop'; Expand-Archive -LiteralPath $env:DOWNLOAD_FILE -DestinationPath $env:EXTRACT_TARGET -Force"
if errorlevel 1 goto prepare_runtime_failed
if exist "%EXTRACT_DIR%\bin\java.exe" set "EXTRACTED_ROOT=%EXTRACT_DIR%"
for /d %%D in ("%EXTRACT_DIR%\*") do if exist "%%~fD\bin\java.exe" set "EXTRACTED_ROOT=%%~fD"
if not defined EXTRACTED_ROOT (
  echo 错误: 下载包中未找到 bin\java.exe。 1>&2
  goto prepare_runtime_failed
)

if /I "%RUNTIME_SOURCE%"=="mirror" (
  if not exist "%EXTRACTED_ROOT%\bin\jlink.exe" (
    echo 错误: 镜像归档中没有可用的 jlink.exe，无法生成精简运行时。 1>&2
    goto prepare_runtime_failed
  )
  echo 镜像提供的是 JDK 归档，正在用 jlink 生成精简运行时...
  "%EXTRACTED_ROOT%\bin\jlink.exe" --add-modules java.se,jdk.unsupported,jdk.crypto.ec,jdk.localedata,jdk.charsets,jdk.zipfs,jdk.security.auth,jdk.naming.dns,jdk.management --strip-debug --no-man-pages --no-header-files --compress=2 --output "%STAGED_RUNTIME%"
  if errorlevel 1 goto prepare_runtime_failed
) else (
  set "COPY_DEST=%STAGED_RUNTIME%"
  powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Stop'; New-Item -ItemType Directory -Path $env:COPY_DEST -Force | Out-Null; Get-ChildItem -LiteralPath $env:EXTRACTED_ROOT -Force | Copy-Item -Destination $env:COPY_DEST -Recurse -Force"
  if errorlevel 1 goto prepare_runtime_failed
)

set "MANIFEST_ROOT=%STAGED_RUNTIME%"
set "MANIFEST_PATH=%RUNTIME_TMP%\runtime-files.manifest"
powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Stop'; $base=$env:MANIFEST_ROOT.TrimEnd('\')+'\'; Get-ChildItem -LiteralPath $env:MANIFEST_ROOT -Recurse -File -Force | ForEach-Object { $_.FullName.Substring($base.Length) } | Set-Content -LiteralPath $env:MANIFEST_PATH -Encoding ASCII"
if errorlevel 1 goto prepare_runtime_failed
copy /Y "%MANIFEST_PATH%" "%STAGED_RUNTIME%\.deepright-runtime-files" >nul
if errorlevel 1 goto prepare_runtime_failed

call :validate_runtime "%STAGED_RUNTIME%"
if errorlevel 1 (
  echo 错误: Java 运行时解压不完整或无法运行，未安装到 server 目录。 1>&2
  goto prepare_runtime_failed
)

set "OLD_RUNTIME=%SERVER_DIR%\.java-runtime.old.%RANDOM%"
if exist "%JAVA_RUNTIME_DIR%" (
  move "%JAVA_RUNTIME_DIR%" "%OLD_RUNTIME%" >nul
  if errorlevel 1 goto prepare_runtime_failed
)
move "%STAGED_RUNTIME%" "%JAVA_RUNTIME_DIR%" >nul
if errorlevel 1 (
  if exist "%OLD_RUNTIME%" move "%OLD_RUNTIME%" "%JAVA_RUNTIME_DIR%" >nul
  goto prepare_runtime_failed
)
if exist "%OLD_RUNTIME%" rmdir /S /Q "%OLD_RUNTIME%"
rmdir /S /Q "%RUNTIME_TMP%"
rmdir "%DOWNLOAD_LOCK_DIR%" 2>nul
echo Java 22 运行时已准备完成。
exit /b 0

:prepare_runtime_failed
echo 错误: Java 22 运行时下载或安装失败，请检查网络和目录权限后重试。 1>&2
if defined RUNTIME_TMP if exist "%RUNTIME_TMP%" rmdir /S /Q "%RUNTIME_TMP%"
if defined DOWNLOAD_LOCK_DIR if exist "%DOWNLOAD_LOCK_DIR%" rmdir "%DOWNLOAD_LOCK_DIR%" 2>nul
exit /b 1

:download_and_verify
set "DOWNLOAD_URL=%~1"
set "EXPECTED_SHA256=%~2"
set "DOWNLOAD_FILE=%~3"
if exist "%DOWNLOAD_FILE%" del /Q "%DOWNLOAD_FILE%"
where curl.exe >nul 2>&1
if not errorlevel 1 (
  curl.exe --fail --location --retry 2 --connect-timeout 20 --progress-bar --output "%DOWNLOAD_FILE%" "%DOWNLOAD_URL%"
) else (
  powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Stop'; [Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12; Invoke-WebRequest -UseBasicParsing -Uri $env:DOWNLOAD_URL -OutFile $env:DOWNLOAD_FILE"
)
if errorlevel 1 (
  if exist "%DOWNLOAD_FILE%" del /Q "%DOWNLOAD_FILE%"
  exit /b 1
)
set "HASH_TARGET=%DOWNLOAD_FILE%"
set "ACTUAL_SHA256="
for /f %%H in ('powershell.exe -NoProfile -Command "(Get-FileHash -LiteralPath $env:HASH_TARGET -Algorithm SHA256).Hash.ToLowerInvariant()" 2^>nul') do set "ACTUAL_SHA256=%%H"
if /I not "%ACTUAL_SHA256%"=="%EXPECTED_SHA256%" (
  echo SHA-256 校验失败，已丢弃下载文件。 1>&2
  del /Q "%DOWNLOAD_FILE%" 2>nul
  exit /b 1
)
echo 下载完成，SHA-256 校验通过。
exit /b 0

:capture_requested_port
set "CURRENT_ARGUMENT=%~1"
if /I "%CURRENT_ARGUMENT:~0,17%"=="--chat.http.port=" set "REQUESTED_PORT=%CURRENT_ARGUMENT:~17%"
exit /b 0
