# Windows 安装、启动与卸载指南

Windows 安装包会在受管的 Ubuntu WSL2 发行版中运行 Linux 版 DeepRight。普通用户双击 `installer.exe` 即可安装或启动；制作、调试发布包时，也可以直接运行包内的 `install.bat`。

## 安装包内容与路径

发布载荷至少包含以下文件和目录：

```text
install.bat
install.ps1
start.bat
DeepRight.ico
integration
config/
site/
plugins/                 # 必须存在且非空
server/deepright-1.0.jar
server/start.sh
helpers/                 # 发布包使用 WSL 沙盒帮助程序时一并提供
```

构建发布包时，可以把 Linux release 内容放进 `build/app/`；如果 `build/app/` 不存在，也可以把安装脚本放在已构建的 Linux release 根目录旁边，以该目录作为安装源。

双击 `installer.exe` 后，安装包会先解压到当前 Windows 用户的缓存目录：

```text
%LocalAppData%\DeepRight\windows-exe\<payload-hash>\
```

桌面和开始菜单快捷方式会启动该目录中的 `start.bat`。WSL 中的主要路径如下：

| 用途 | 路径 |
|---|---|
| WSL 发行版 | `deepright` |
| WSL 默认用户 | `deepright` |
| WSL 虚拟磁盘 | `C:\WSL\deepright` |
| WSL 应用目录 | `/app` |
| 服务端 JAR 和启动脚本 | `/app/server` |
| WSL 运行数据目录 | `/home/deepright/deepright` |
| 安装完成标记 | `C:\ProgramData\deepright\.deepright_installed` |

安装器只管理名为 `deepright` 的发行版，不会导出、注销、修改或删除已有的 `Ubuntu` 或其他用户发行版。

## 首次安装

1. 在 Windows 上双击 `installer.exe`。如果使用未封装的发布目录，则双击 `install.bat`；脚本会请求管理员权限。
2. 若电脑尚未启用 WSL2，按提示安装所需组件并重启 Windows。
3. 首次创建 `deepright` 发行版时，选择 Ubuntu 下载来源：
   - **Microsoft 官方（推荐）**：先使用官方 WSL Ubuntu 安装流程；失败后自动下载官方 Rootfs 并导入 `deepright`。
   - **清华镜像**：下载 Ubuntu 24.04 Base Rootfs 并导入 `deepright`，之后将 APT 源切换为清华镜像。
4. 等待安装器创建发行版、创建 `deepright` 用户、补齐依赖、复制发布文件并启动服务。

Rootfs 架构会按 Windows 主机自动选择 amd64 或 arm64。

如需通过管理员 PowerShell 预先指定来源，可运行：

```powershell
.\install.ps1 -UbuntuSource official
.\install.ps1 -UbuntuSource tsinghua
```

选择清华源时，amd64 使用 `https://mirrors.tuna.tsinghua.edu.cn/ubuntu/`，arm64 使用 `https://mirrors.tuna.tsinghua.edu.cn/ubuntu-ports/`。安装器会在同目录将原有 `ubuntu.sources` 或 `sources.list` 备份为 `.deepright.bak`。如果清华源更新或依赖安装失败，安装器会恢复官方源并重试；后续依赖改用官方源。

PowerShell 内置 HTTPS 下载器遇到 TLS 或连接错误时，安装器会依次尝试 Windows 自带的 `curl.exe` 和 BITS。清华镜像的 HTTPS 下载器都失败时，会回退到 Ubuntu 官方 WSL Rootfs；安装过程不使用 HTTP，也不要求手动下载或执行 `wsl --import`。

### 安装器自动补齐的依赖

- `apt-get update` 和每个软件包的一次安装尝试最多运行 10 分钟；超时后安装器会结束该操作并继续处理后续依赖。
- `sudo`、`git`、`python3`、`python3-pip`、`curl`、`build-essential`、`ffmpeg`、`bubblewrap`、`xdg-utils` 按单个软件包补齐。安装器以 root 执行 APT 操作，因此即使精简 Rootfs 尚未安装 `sudo` 也能补齐它。
- Node.js 依次尝试 NodeSource 20.x 和 Ubuntu APT（`nodejs`、`npm`）。
- 最终安装失败的软件包会记录在控制台和 `install.log`，但不会阻断后续依赖处理和应用启动。

## 启动 DeepRight

安装后可双击桌面或开始菜单中的 **DeepRight** 快捷方式，也可双击 `start.bat`。再次双击 `installer.exe` 时，如果安装状态正常，会直接启动；如果关键文件缺失或 WSL 环境损坏，则会重新进入安装流程。

启动入口会等待 WSL 服务就绪，再由当前 Windows 登录会话的默认浏览器打开：

```text
http://localhost:<config/config.json 中的 port>/launch
```

启动端口来自发布物中的 `config/config.json`。构建包时会把这个端口写入 `start.bat` 和 `install.ps1`，浏览器启动不会固定回退到 `8080`。

WSL 启动包装脚本使用以下命令启动 Integration：

```sh
/usr/bin/env HOME=/home/deepright TERM=xterm-256color \
  DEEPRIGHT_INTEGRATION_SKIP_BROWSER=1 /app/integration start
```

包装脚本会以 root 启动服务，并以 `HOME=/home/deepright` 保留原有用户数据目录；它会读取非特权 `deepright` 用户 `.bashrc` 中的 `PATH`，不会以 root 执行该用户的 shell 配置。从 `deepright` 用户直接运行包装脚本时会使用已配置的免密 `sudo`；Windows 启动入口也能在精简 Rootfs 尚未安装 `sudo` 时启动服务。Windows 启动器在当前 Windows 会话打开浏览器，所以 WSL/root 进程不需要启动 Linux 浏览器。

VoxCPM 依赖检查会在每次请求时扫描受管 CPython 安装目录。若 `pip` 在服务启动后才安装完依赖，再次点击“音频”即可重新检查，无需重启。

WSL 启动日志位于：

```text
/home/deepright/deepright/integration.log
```

日志会记录包装脚本和启动命令、PID 文件路径、启动器与 Integration 进程 PID，以及退出码、UID 和用户名。`integration_uid=0 integration_user=root` 表示 Integration 已以 root 身份运行。

## 重复安装和更新行为

- 如果 `deepright` 发行版已存在且可正常启动，安装器只刷新应用文件，不会重新导入 Rootfs，也不会再次询问下载源。
- 安装器只为 `deepright` 创建默认用户并安装应用；不会更改用户已有的 `Ubuntu` 或其他发行版。
- 每次安装都会先清空 WSL 的 `/app`，再复制当前发布文件。`plugins/` 必须存在且非空；复制后安装器会比较 WSL 中的插件与发布包内容，不一致时会报错终止，避免启动旧版或残缺插件。
- 更新应用文件不会注销 `deepright` 发行版，也不会删除 `/home/deepright/deepright` 下的运行数据。
- 如果需要跳过安装完成后的自动启动，可在 PowerShell 执行：

```powershell
.\install.ps1 -SkipLaunch
```

## 卸载

### 默认卸载：保留 WSL 发行版和用户数据

推荐双击 `uninstaller.exe` 并按提示确认。默认卸载会删除应用程序并保留现有 agent-dir 数据、WSL 发行版和其他用户数据。

如需手动完成默认卸载：

1. 删除桌面和开始菜单中的 DeepRight 快捷方式。
2. 删除 Windows 安装标记和安装缓存：

   ```text
   C:\ProgramData\deepright\.deepright_installed
   %LocalAppData%\DeepRight
   ```

   保留 `C:\ProgramData\deepright` 目录及其中其他内容。

3. 以管理员身份打开 PowerShell，删除 WSL 应用文件：

   ```powershell
   wsl --shutdown
   wsl -d deepright -u root -- bash -c "rm -rf /app /home/deepright/start-deepright.sh /home/deepright/.deepright_initialized"
   ```

默认卸载保留 `~/deepright/agent` 和 `deepright` 发行版。若缓存目录正被卸载器、资源管理器或刚关闭的启动器占用，卸载器会在自身退出后最多重试删除 60 秒。

### 完全卸载：删除发行版和全部 WSL 数据

确认不再需要 `deepright` 中的任何数据后，以管理员身份在 PowerShell 执行：

```powershell
wsl --shutdown
wsl --unregister deepright
```

然后删除虚拟磁盘目录：

```text
C:\WSL\deepright
```

`wsl --unregister deepright` 会删除该发行版及其中全部数据。它不会删除用户单独安装的其他 WSL 发行版。

## 常见问题

### 安装后提示需要重启，或出现 `HCS_E_SERVICE_NOT_AVAILABLE` / `Wsl/Service/RegisterDistro/CreateVm`

这是 WSL2 虚拟机组件尚未生效时的提示。若安装器询问是否立即重启，选择 `y` 会重启 Windows；选择 `n` 后请完整重启，再以管理员身份运行 `install.bat`。

重启后仍报错时，以管理员身份打开 PowerShell 并运行：

```powershell
dism.exe /online /enable-feature /featurename:Microsoft-Windows-Subsystem-Linux /all /norestart
dism.exe /online /enable-feature /featurename:VirtualMachinePlatform /all /norestart
bcdedit /set hypervisorlaunchtype auto
```

再次重启 Windows 后重试。仍无法导入时，确认 BIOS/UEFI 已启用 Intel VT-x 或 AMD-V，并保留安装目录中的 `install.log` 以便排查。

### 双击 `start.bat` 提示尚未安装

当前 `deepright` 发行版缺少 `/app/integration` 或 `/home/deepright/start-deepright.sh`。先运行 `install.bat` 完成安装。

### 卸载后如何重新安装

若执行了默认卸载，重新双击 `installer.exe` 即可重新复制应用文件，继续使用保留的 `deepright` 发行版和数据。若执行了完全卸载，则重新运行 `installer.exe`，按首次安装步骤创建 WSL 环境。
