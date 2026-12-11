package main

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	localServerDefaultPort = 19876
	localServerJARName     = "deepright-1.0.jar"
	localServerLogName     = "deepright-server.log"
	localServerLogLimit    = 128 * 1024
)

var (
	localServerLifecycleMu   sync.Mutex
	localServerAssetsMu      sync.Mutex
	localServerStarting      = map[int]bool{}
	localServerStartedPorts  = map[int]struct{}{}
	localServerStartCommands = map[int]*exec.Cmd{}
)

type localServerStartRequest struct {
	Port         int  `json:"port"`
	PreviousPort int  `json:"previousPort"`
	StartIfFree  bool `json:"startIfFree"`
}

type localServerStopRequest struct {
	Ports []int `json:"ports"`
}

func localServerJSON(w http.ResponseWriter, code int, payload map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func localServerError(w http.ResponseWriter, code int, message string) {
	localServerJSON(w, code, map[string]any{"status": 1, "content": message})
}

func localServerPort(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return localServerDefaultPort, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65435 {
		return 0, fmt.Errorf("本地服务端口必须是 1–65435 的整数，以便端口 +100 不超过 65535")
	}
	return port, nil
}

func localServerRequestPort(r *http.Request) (int, error) {
	if r == nil || r.URL == nil {
		return localServerDefaultPort, nil
	}
	return localServerPort(r.URL.Query().Get("port"))
}

func localServerPreviousRequestPort(r *http.Request) (int, error) {
	if r == nil || r.URL == nil {
		return 0, nil
	}
	raw := strings.TrimSpace(r.URL.Query().Get("previousPort"))
	if raw == "" {
		return 0, nil
	}
	return localServerPort(raw)
}

func localServerDataDir() (string, error) {
	if runtime.GOOS == "darwin" {
		if base := strings.TrimSpace(integrationBundleRuntimeBaseDir()); base != "" {
			return filepath.Join(base, "server"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("无法确定 macOS 用户目录: %w", err)
		}
		if strings.TrimSpace(home) == "" {
			return "", fmt.Errorf("无法确定 macOS 用户目录")
		}
		return filepath.Join(home, "Library", "Application Support", "deepright", "server"), nil
	}
	if runtime.GOOS == "windows" {
		base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if base == "" {
			return "", fmt.Errorf("LOCALAPPDATA 未设置，无法确定 Windows 用户目录")
		}
		return filepath.Join(base, "DeepRight", "server"), nil
	}
	if runtime.GOOS == "linux" {
		// This also yields /home/deepright/.local/share/deepright/server for the
		// Windows WSL integration runtime.
		base := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
		if base == "" || !filepath.IsAbs(base) {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("无法确定 Linux 用户目录: %w", err)
			}
			if strings.TrimSpace(home) == "" {
				return "", fmt.Errorf("无法确定 Linux 用户目录")
			}
			base = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(base, "deepright", "server"), nil
	}
	return "", fmt.Errorf("当前系统暂不支持本地服务: %s", runtime.GOOS)
}

func localServerBundledDir() string {
	base := strings.TrimSpace(integrationResourcesDir())
	if base == "" {
		return ""
	}
	return filepath.Join(base, "server")
}

func localServerFileMD5(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func copyLocalServerFileIfChanged(source, destination string, mode os.FileMode) error {
	sourceHash, err := localServerFileMD5(source)
	if err != nil {
		return fmt.Errorf("读取源文件 MD5 失败: %w", err)
	}
	destinationInfo, err := os.Stat(destination)
	if err == nil {
		if destinationInfo.IsDir() {
			return fmt.Errorf("目标路径是目录: %s", destination)
		}
		destinationHash, hashErr := localServerFileMD5(destination)
		if hashErr != nil {
			return fmt.Errorf("读取目标文件 MD5 失败: %w", hashErr)
		}
		if sourceHash == destinationHash {
			return nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return copyLocalServerFile(source, destination, mode)
}

func copyLocalServerFile(source, destination string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	sourceFile, err := os.Open(source)
	if err != nil {
		return err
	}
	defer sourceFile.Close()
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".deepright-server-copy-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := io.Copy(tmp, sourceFile); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Rename(tmpName, destination)
	}
	backupName := destination + ".deepright-backup"
	_ = os.Remove(backupName)
	if err := os.Rename(destination, backupName); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmpName, destination); err != nil {
		_ = os.Rename(backupName, destination)
		return err
	}
	_ = os.Remove(backupName)
	return nil
}

// prepareLocalServerFiles copies the bundled server assets into a writable,
// per-user directory. Packaged files are replaced only when their MD5 changes;
// the downloaded Java runtime and logs remain untouched.
func prepareLocalServerFiles() (string, error) {
	localServerAssetsMu.Lock()
	defer localServerAssetsMu.Unlock()

	serverDir, err := localServerDataDir()
	if err != nil {
		return "", err
	}
	bundledDir := localServerBundledDir()
	if bundledDir == "" {
		return "", fmt.Errorf("无法定位客户端内置服务端资源")
	}
	bundledJAR := filepath.Join(bundledDir, localServerJARName)
	if info, err := os.Stat(bundledJAR); err != nil || info.IsDir() {
		return "", fmt.Errorf("客户端安装包未包含服务端 JAR: %s", bundledJAR)
	}
	bundledScript := filepath.Join(bundledDir, "start.sh")
	if info, err := os.Stat(bundledScript); err != nil || info.IsDir() {
		return "", fmt.Errorf("客户端安装包未包含服务端启动脚本: %s", bundledScript)
	}
	if err := os.MkdirAll(serverDir, 0o755); err != nil {
		return "", fmt.Errorf("创建本地服务目录失败: %w", err)
	}
	localJAR := filepath.Join(serverDir, localServerJARName)
	if err := copyLocalServerFileIfChanged(bundledJAR, localJAR, 0o644); err != nil {
		return "", fmt.Errorf("同步服务端 JAR 失败: %w", err)
	}
	if err := copyLocalServerFileIfChanged(bundledScript, filepath.Join(serverDir, "start.sh"), 0o755); err != nil {
		return "", fmt.Errorf("同步服务端启动脚本失败: %w", err)
	}
	if bundledBatch := filepath.Join(bundledDir, "start.bat"); fileExists(bundledBatch) {
		if err := copyLocalServerFileIfChanged(bundledBatch, filepath.Join(serverDir, "start.bat"), 0o644); err != nil {
			return "", fmt.Errorf("同步 Windows 服务端启动脚本失败: %w", err)
		}
	}
	return serverDir, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func ensureBundledLocalServerFilesAtStartup() {
	bundledDir := localServerBundledDir()
	if bundledDir == "" {
		return
	}
	bundledJAR := filepath.Join(bundledDir, localServerJARName)
	if !fileExists(bundledJAR) {
		return
	}
	serverDir, err := prepareLocalServerFiles()
	if err != nil {
		log.Printf("local server assets could not be prepared: %v", err)
		return
	}
	log.Printf("local server assets are ready: %s", serverDir)
}

func localServerLogPath(serverDir string) string {
	return filepath.Join(serverDir, "logs", localServerLogName)
}

func localServerPortListenerPIDs(port int) ([]int, error) {
	switch runtime.GOOS {
	case "linux":
		return linuxLocalServerPortListenerPIDs(port)
	case "darwin":
		output, err := exec.Command("lsof", "-nP", "-t", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN").Output()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				return nil, nil
			}
			return nil, fmt.Errorf("查找占用端口的进程失败: %w", err)
		}
		return parseLocalServerPIDs(string(output)), nil
	case "windows":
		output, err := exec.Command("netstat", "-ano", "-p", "tcp").Output()
		if err != nil {
			return nil, fmt.Errorf("查询 Windows 端口进程失败: %w", err)
		}
		portSuffix := ":" + strconv.Itoa(port)
		var pids []int
		scanner := bufio.NewScanner(strings.NewReader(string(output)))
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) < 5 || !strings.EqualFold(fields[3], "LISTENING") || !strings.HasSuffix(fields[1], portSuffix) {
				continue
			}
			if pid, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
				pids = append(pids, pid)
			}
		}
		return uniqueLocalServerPIDs(pids), nil
	default:
		return nil, fmt.Errorf("暂不支持检测 %s 的端口占用进程", runtime.GOOS)
	}
}

func parseLocalServerPIDs(text string) []int {
	var pids []int
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		if pid, err := strconv.Atoi(strings.TrimSpace(scanner.Text())); err == nil && pid > 0 {
			pids = append(pids, pid)
		}
	}
	return uniqueLocalServerPIDs(pids)
}

func uniqueLocalServerPIDs(pids []int) []int {
	seen := make(map[int]struct{}, len(pids))
	out := make([]int, 0, len(pids))
	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		if _, ok := seen[pid]; ok {
			continue
		}
		seen[pid] = struct{}{}
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}

func uniqueLocalServerPorts(ports []int) []int {
	seen := make(map[int]struct{}, len(ports))
	out := make([]int, 0, len(ports))
	for _, port := range ports {
		if port < 1 || port > 65435 {
			continue
		}
		if _, ok := seen[port]; ok {
			continue
		}
		seen[port] = struct{}{}
		out = append(out, port)
	}
	sort.Ints(out)
	return out
}

func linuxLocalServerPortListenerPIDs(port int) ([]int, error) {
	listeners := make(map[string]struct{})
	for _, procFile := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		file, err := os.Open(procFile)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("读取 Linux TCP 状态失败: %w", err)
		}
		scanner := bufio.NewScanner(file)
		if scanner.Scan() { // header
			for scanner.Scan() {
				fields := strings.Fields(scanner.Text())
				if len(fields) < 10 || fields[3] != "0A" { // TCP_LISTEN
					continue
				}
				address := fields[1]
				colon := strings.LastIndexByte(address, ':')
				if colon < 0 {
					continue
				}
				portNumber, err := strconv.ParseUint(address[colon+1:], 16, 16)
				if err == nil && int(portNumber) == port {
					listeners[fields[9]] = struct{}{}
				}
			}
		}
		readErr := scanner.Err()
		_ = file.Close()
		if readErr != nil {
			return nil, fmt.Errorf("解析 Linux TCP 状态失败: %w", readErr)
		}
	}
	if len(listeners) == 0 {
		return nil, nil
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("读取 Linux 进程表失败: %w", err)
	}
	var pids []int
	for _, process := range entries {
		pid, err := strconv.Atoi(process.Name())
		if err != nil {
			continue
		}
		fds, err := os.ReadDir(filepath.Join("/proc", process.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join("/proc", process.Name(), "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
			if _, ok := listeners[inode]; ok {
				pids = append(pids, pid)
				break
			}
		}
	}
	return uniqueLocalServerPIDs(pids), nil
}

func localServerPortState(port int) (bool, []int, error) {
	// On macOS, Java may listen on the IPv6 wildcard address (*:port) while
	// allowing a separate bind to 127.0.0.1:port. Check actual listeners first
	// so that the loopback bind probe does not mistake that port for free.
	if runtime.GOOS == "darwin" {
		if _, lookErr := exec.LookPath("lsof"); lookErr == nil {
			pids, err := localServerPortListenerPIDs(port)
			if err != nil {
				return false, nil, err
			}
			if len(pids) > 0 {
				return true, pids, nil
			}
		}
	}

	listener, listenErr := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if listenErr == nil {
		_ = listener.Close()
		return false, nil, nil
	}
	if !errors.Is(listenErr, syscall.EADDRINUSE) {
		return false, nil, fmt.Errorf("检查端口 %d 失败: %w", port, listenErr)
	}
	pids, err := localServerPortListenerPIDs(port)
	if err != nil {
		return false, nil, err
	}
	return true, pids, nil
}

func localServerManagedPortState(port int) ([]int, []int, error) {
	return localServerManagedPortsState([]int{port})
}

func localServerManagedPortsState(servicePorts []int) ([]int, []int, error) {
	var occupiedPorts []int
	var pids []int
	seen := make(map[int]struct{}, len(servicePorts)*2)
	for _, servicePort := range servicePorts {
		if servicePort < 1 || servicePort > 65435 {
			continue
		}
		for _, managedPort := range []int{servicePort, servicePort + 100} {
			if managedPort < 1 || managedPort > 65535 {
				continue
			}
			if _, ok := seen[managedPort]; ok {
				continue
			}
			seen[managedPort] = struct{}{}
			occupied, portPIDs, err := localServerPortState(managedPort)
			if err != nil {
				return nil, nil, err
			}
			if occupied {
				occupiedPorts = append(occupiedPorts, managedPort)
				pids = append(pids, portPIDs...)
			}
		}
	}
	sort.Ints(occupiedPorts)
	return occupiedPorts, uniqueLocalServerPIDs(pids), nil
}

func localServerPaths(serverDir string, port int) map[string]any {
	javaName := "java"
	if runtime.GOOS == "windows" {
		javaName = "java.exe"
	}
	runtimePath := filepath.Join(serverDir, "java-runtime", "bin", javaName)
	return map[string]any{
		"serverDir":        serverDir,
		"jarPath":          filepath.Join(serverDir, localServerJARName),
		"runtimePath":      runtimePath,
		"runtimeAvailable": fileExists(runtimePath),
		"logPath":          localServerLogPath(serverDir),
		"port":             port,
		"redisPort":        port + 100,
	}
}

func handleLocalServerStatus(w http.ResponseWriter, r *http.Request) {
	if !isLocalManagementRequest(r) {
		localServerError(w, http.StatusForbidden, "仅允许本机管理本地服务")
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	port, err := localServerRequestPort(r)
	if err != nil {
		localServerError(w, http.StatusBadRequest, err.Error())
		return
	}
	previousPort, err := localServerPreviousRequestPort(r)
	if err != nil {
		localServerError(w, http.StatusBadRequest, err.Error())
		return
	}
	serverDir, dirErr := localServerDataDir()
	starting := false
	servicePorts := []int{port, previousPort}
	localServerLifecycleMu.Lock()
	starting = localServerStarting[port] || (previousPort > 0 && localServerStarting[previousPort])
	for managedPort := range localServerStartedPorts {
		servicePorts = append(servicePorts, managedPort)
		starting = starting || localServerStarting[managedPort]
	}
	localServerLifecycleMu.Unlock()
	if dirErr != nil {
		localServerError(w, http.StatusInternalServerError, dirErr.Error())
		return
	}
	occupiedPorts, pids, err := localServerManagedPortsState(servicePorts)
	if err != nil {
		localServerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	javaProcessesByPort, err := localServerJavaProcessPorts(serverDir)
	if err != nil {
		localServerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	javaServicePorts := make(map[int]struct{})
	for _, servicePort := range servicePorts {
		if servicePIDs := javaProcessesByPort[servicePort]; len(servicePIDs) > 0 {
			javaServicePorts[servicePort] = struct{}{}
			pids = append(pids, servicePIDs...)
		}
	}
	pids = uniqueLocalServerPIDs(pids)
	data := localServerPaths(serverDir, port)
	data["occupied"] = len(occupiedPorts) > 0 || len(javaServicePorts) > 0
	data["occupiedPorts"] = occupiedPorts
	occupiedSet := make(map[int]struct{}, len(occupiedPorts))
	for _, occupiedPort := range occupiedPorts {
		occupiedSet[occupiedPort] = struct{}{}
	}
	activeServicePorts := make([]int, 0, len(servicePorts))
	seenServicePorts := make(map[int]struct{}, len(servicePorts))
	for _, servicePort := range servicePorts {
		if servicePort < 1 || servicePort > 65435 {
			continue
		}
		if _, ok := seenServicePorts[servicePort]; ok {
			continue
		}
		seenServicePorts[servicePort] = struct{}{}
		_, httpPortOccupied := occupiedSet[servicePort]
		_, redisPortOccupied := occupiedSet[servicePort+100]
		_, javaProcessRunning := javaServicePorts[servicePort]
		if httpPortOccupied || redisPortOccupied || javaProcessRunning {
			activeServicePorts = append(activeServicePorts, servicePort)
		}
	}
	sort.Ints(activeServicePorts)
	data["activeServicePorts"] = activeServicePorts
	data["pids"] = pids
	data["starting"] = starting
	data["assetsAvailable"] = fileExists(filepath.Join(localServerBundledDir(), localServerJARName))
	localServerJSON(w, http.StatusOK, map[string]any{"status": 0, "data": data})
}

func tailLocalServerLog(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	start := info.Size() - localServerLogLimit
	if start < 0 {
		start = 0
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return "", err
	}
	content, err := io.ReadAll(file)
	return strings.ReplaceAll(string(content), "\r", "\n"), err
}

func handleLocalServerLog(w http.ResponseWriter, r *http.Request) {
	if !isLocalManagementRequest(r) {
		localServerError(w, http.StatusForbidden, "仅允许本机读取本地服务日志")
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	serverDir, err := localServerDataDir()
	if err != nil {
		localServerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	content, err := tailLocalServerLog(localServerLogPath(serverDir))
	if err != nil {
		localServerError(w, http.StatusInternalServerError, "读取本地服务日志失败: "+err.Error())
		return
	}
	localServerJSON(w, http.StatusOK, map[string]any{"status": 0, "data": map[string]string{"log": content}})
}

func handleLocalServerStop(w http.ResponseWriter, r *http.Request) {
	if !isLocalManagementRequest(r) {
		localServerError(w, http.StatusForbidden, "仅允许本机停止本地服务")
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload localServerStopRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
			localServerError(w, http.StatusBadRequest, "停止参数不是有效 JSON")
			return
		}
	}
	for _, port := range payload.Ports {
		if port < 1 || port > 65435 {
			localServerError(w, http.StatusBadRequest, "本地服务端口必须是 1–65435 的整数，以便端口 +100 不超过 65535")
			return
		}
	}
	serverDir, err := localServerDataDir()
	if err != nil {
		localServerError(w, http.StatusInternalServerError, err.Error())
		return
	}

	localServerLifecycleMu.Lock()
	defer localServerLifecycleMu.Unlock()
	servicePorts := append([]int(nil), payload.Ports...)
	for startedPort := range localServerStartedPorts {
		servicePorts = append(servicePorts, startedPort)
	}
	for startingPort, starting := range localServerStarting {
		if starting {
			servicePorts = append(servicePorts, startingPort)
		}
	}
	servicePorts = uniqueLocalServerPorts(servicePorts)
	if len(servicePorts) == 0 {
		localServerJSON(w, http.StatusOK, map[string]any{"status": 0, "data": map[string]any{"stopped": false, "ports": []int{}}})
		return
	}
	var launcherPIDs []int
	for _, servicePort := range servicePorts {
		if command := localServerStartCommands[servicePort]; command != nil && command.Process != nil {
			launcherPIDs = append(launcherPIDs, command.Process.Pid)
		}
	}
	launcherPIDs = uniqueLocalServerPIDs(launcherPIDs)
	if err := forceStopLocalServerTargets(serverDir, servicePorts, launcherPIDs); err != nil {
		localServerError(w, http.StatusConflict, err.Error())
		return
	}
	for _, servicePort := range servicePorts {
		delete(localServerStartedPorts, servicePort)
		delete(localServerStarting, servicePort)
		delete(localServerStartCommands, servicePort)
	}
	localServerJSON(w, http.StatusOK, map[string]any{"status": 0, "data": map[string]any{"stopped": true, "ports": servicePorts}})
}

func waitLocalServerManagedPortsReleased(port int, timeout time.Duration) error {
	return waitLocalServerPortSetsReleased([]int{port}, timeout)
}

func waitLocalServerPortSetsReleased(servicePorts []int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		occupiedPorts, _, err := localServerManagedPortsState(servicePorts)
		if err == nil && len(occupiedPorts) == 0 {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("等待本地服务端口集合及各自的 +100 Redis 端口释放超时")
}

func localServerProcessExists(pid int) bool {
	if pid <= 0 {
		return false
	}
	if runtime.GOOS == "windows" {
		command := fmt.Sprintf("if (Get-Process -Id %d -ErrorAction SilentlyContinue) { exit 0 } else { exit 1 }", pid)
		return exec.Command("powershell.exe", "-NoProfile", "-Command", command).Run() == nil
	}
	output, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "pid=").Output()
	return err == nil && strings.TrimSpace(string(output)) != ""
}

func waitLocalServerRestartTargetsReleased(serverDir string, servicePorts, launcherPIDs []int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		occupiedPorts, _, portErr := localServerManagedPortsState(servicePorts)
		javaProcessesByPort, processErr := localServerJavaProcessPorts(serverDir)
		javaProcessRunning := false
		for _, servicePort := range servicePorts {
			if len(javaProcessesByPort[servicePort]) > 0 {
				javaProcessRunning = true
				break
			}
		}
		launcherRunning := false
		for _, pid := range launcherPIDs {
			if localServerProcessExists(pid) {
				launcherRunning = true
				break
			}
		}
		if portErr == nil && processErr == nil && len(occupiedPorts) == 0 && !javaProcessRunning && !launcherRunning {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("等待本地服务 JVM、服务端口及各自的 +100 Redis 端口释放超时")
}

func forceStopLocalServerTargets(serverDir string, servicePorts, launcherPIDs []int) error {
	servicePorts = uniqueLocalServerPorts(servicePorts)
	occupiedPorts, pids, err := localServerManagedPortsState(servicePorts)
	if err != nil {
		return err
	}
	javaProcessesByPort, err := localServerJavaProcessPorts(serverDir)
	if err != nil {
		return err
	}
	for _, servicePort := range servicePorts {
		pids = append(pids, javaProcessesByPort[servicePort]...)
	}
	pids = uniqueLocalServerPIDs(append(pids, launcherPIDs...))
	if len(occupiedPorts) == 0 && len(pids) == 0 {
		return nil
	}
	for _, pid := range pids {
		if pid == os.Getpid() {
			return fmt.Errorf("本地服务端口或其 +100 端口被 DeepRight 客户端本身占用，不能终止客户端进程")
		}
	}
	if len(occupiedPorts) > 0 && len(pids) == 0 {
		return fmt.Errorf("检测端口被占用：%v", occupiedPorts)
	}
	for _, pid := range pids {
		process, findErr := os.FindProcess(pid)
		if findErr != nil {
			return fmt.Errorf("无法定位端口占用进程 PID %d: %w", pid, findErr)
		}
		if killErr := process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) && !errors.Is(killErr, syscall.ESRCH) {
			return fmt.Errorf("强制终止端口占用进程 PID %d 失败: %w", pid, killErr)
		}
	}
	return waitLocalServerRestartTargetsReleased(serverDir, servicePorts, launcherPIDs, 5*time.Second)
}

func appendLocalServerLog(serverDir, message string) {
	path := localServerLogPath(serverDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("create local server log directory failed: %v", err)
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("open local server log failed: %v", err)
		return
	}
	_, _ = fmt.Fprintln(file, message)
	_ = file.Close()
}

func localServerJavaProcessPIDs(serverDir string) ([]int, error) {
	jarPath := filepath.Clean(filepath.Join(serverDir, localServerJARName))
	var output []byte
	var err error
	if runtime.GOOS == "windows" {
		output, err = exec.Command("powershell.exe", "-NoProfile", "-Command", `Get-CimInstance Win32_Process | Where-Object { $_.Name -ieq 'java.exe' -and $_.CommandLine } | ForEach-Object { "$($_.ProcessId)|$($_.CommandLine)" }`).Output()
	} else {
		output, err = exec.Command("ps", "-ww", "-ax", "-o", "pid=", "-o", "command=").Output()
	}
	if err != nil {
		return nil, fmt.Errorf("查找本地服务 Java 进程失败: %w", err)
	}

	var pids []int
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		var pidText, commandLine string
		if runtime.GOOS == "windows" {
			parts := strings.SplitN(line, "|", 2)
			if len(parts) != 2 {
				continue
			}
			pidText, commandLine = parts[0], parts[1]
		} else {
			separator := strings.IndexAny(line, " \t")
			if separator < 0 {
				continue
			}
			pidText, commandLine = line[:separator], strings.TrimSpace(line[separator:])
		}
		pid, parseErr := strconv.Atoi(strings.TrimSpace(pidText))
		if parseErr != nil || pid <= 0 {
			continue
		}
		if strings.Contains(strings.ToLower(commandLine), strings.ToLower(jarPath)) {
			pids = append(pids, pid)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取本地服务进程列表失败: %w", err)
	}
	return uniqueLocalServerPIDs(pids), nil
}

func localServerJavaRequestedPort(commandLine string) int {
	args := strings.Fields(commandLine)
	for index, arg := range args {
		arg = strings.Trim(arg, `"'`)
		for _, prefix := range []string{"--chat.http.port=", "-Dchat.http.port="} {
			if strings.HasPrefix(arg, prefix) {
				port, err := strconv.Atoi(strings.TrimPrefix(arg, prefix))
				if err == nil && port >= 1 && port <= 65435 {
					return port
				}
				return 0
			}
		}
		if arg == "--chat.http.port" && index+1 < len(args) {
			port, err := strconv.Atoi(strings.Trim(args[index+1], `"'`))
			if err == nil && port >= 1 && port <= 65435 {
				return port
			}
			return 0
		}
	}
	return 0
}

// localServerJavaProcessPorts finds live JVMs running this server JAR and maps
// their requested HTTP ports to PIDs. A JVM can remain alive after a bind
// failure without owning a listening socket, so socket checks alone do not
// reliably identify a server that needs restarting.
func localServerJavaProcessPorts(serverDir string) (map[int][]int, error) {
	jarPath := filepath.Clean(filepath.Join(serverDir, localServerJARName))
	var output []byte
	var err error
	if runtime.GOOS == "windows" {
		output, err = exec.Command("powershell.exe", "-NoProfile", "-Command", `Get-CimInstance Win32_Process | Where-Object { $_.Name -ieq 'java.exe' -and $_.CommandLine } | ForEach-Object { "$($_.ProcessId)|$($_.CommandLine)" }`).Output()
	} else {
		output, err = exec.Command("ps", "-ww", "-ax", "-o", "pid=", "-o", "command=").Output()
	}
	if err != nil {
		return nil, fmt.Errorf("查找本地服务 Java 进程失败: %w", err)
	}

	processesByPort := make(map[int][]int)
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		var pidText, commandLine string
		if runtime.GOOS == "windows" {
			parts := strings.SplitN(line, "|", 2)
			if len(parts) != 2 {
				continue
			}
			pidText, commandLine = parts[0], parts[1]
		} else {
			separator := strings.IndexAny(line, " \t")
			if separator < 0 {
				continue
			}
			pidText, commandLine = line[:separator], strings.TrimSpace(line[separator:])
		}
		pid, parseErr := strconv.Atoi(strings.TrimSpace(pidText))
		if parseErr != nil || pid <= 0 || !strings.Contains(strings.ToLower(commandLine), strings.ToLower(jarPath)) {
			continue
		}
		port := localServerJavaRequestedPort(commandLine)
		if port == 0 {
			continue
		}
		processesByPort[port] = append(processesByPort[port], pid)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取本地服务 Java 进程列表失败: %w", err)
	}
	for port, pids := range processesByPort {
		processesByPort[port] = uniqueLocalServerPIDs(pids)
	}
	return processesByPort, nil
}

func startLocalServerProcess(serverDir string, port int) error {
	launcher := filepath.Join(serverDir, "start.sh")
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		launcher = filepath.Join(serverDir, "start.bat")
		if !fileExists(launcher) {
			return fmt.Errorf("Windows 服务端启动脚本不存在: %s", launcher)
		}
		cmd = exec.Command("cmd.exe", "/C", `"`+launcher+`" --chat.http.port=`+strconv.Itoa(port))
	} else {
		if !fileExists(launcher) {
			return fmt.Errorf("服务端启动脚本不存在: %s", launcher)
		}
		cmd = exec.Command("bash", launcher, "--chat.http.port="+strconv.Itoa(port))
	}
	cmd.Dir = serverDir
	logPath := localServerLogPath(serverDir)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return fmt.Errorf("创建本地服务日志目录失败: %w", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("打开本地服务日志失败: %w", err)
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = localServerStartEnvironment(port)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("执行服务端启动脚本失败: %w", err)
	}
	_ = logFile.Close()
	localServerStarting[port] = true
	localServerStartCommands[port] = cmd
	go func() {
		err := cmd.Wait()
		localServerLifecycleMu.Lock()
		delete(localServerStarting, port)
		delete(localServerStartCommands, port)
		localServerLifecycleMu.Unlock()
		if err != nil {
			appendLocalServerLog(serverDir, "服务端启动脚本退出，错误: "+err.Error())
		}
	}()
	return nil
}

// stopManagedLocalServers terminates server processes launched by this client
// when the integration process exits. Each server owns its configured HTTP
// port and the corresponding Redis port at +100.
func stopManagedLocalServers() {
	localServerLifecycleMu.Lock()
	ports := make([]int, 0, len(localServerStartedPorts))
	for port := range localServerStartedPorts {
		ports = append(ports, port)
	}
	commands := make([]*exec.Cmd, 0, len(localServerStartCommands))
	for _, cmd := range localServerStartCommands {
		commands = append(commands, cmd)
	}
	clear(localServerStartedPorts)
	clear(localServerStartCommands)
	clear(localServerStarting)
	localServerLifecycleMu.Unlock()

	if len(ports) == 0 && len(commands) == 0 {
		return
	}
	sort.Ints(ports)
	serverDir, dirErr := localServerDataDir()
	for _, cmd := range commands {
		if cmd == nil || cmd.Process == nil {
			continue
		}
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) && !errors.Is(err, syscall.ESRCH) {
			log.Printf("local server launcher shutdown failed: %v", err)
		}
	}
	if dirErr == nil && len(ports) > 0 {
		javaPIDs, err := localServerJavaProcessPIDs(serverDir)
		if err != nil {
			log.Printf("local server shutdown: %v", err)
		} else {
			for _, pid := range javaPIDs {
				if pid == os.Getpid() {
					continue
				}
				process, findErr := os.FindProcess(pid)
				if findErr != nil {
					log.Printf("local server shutdown: locate Java PID %d failed: %v", pid, findErr)
					continue
				}
				if killErr := process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) && !errors.Is(killErr, syscall.ESRCH) {
					log.Printf("local server shutdown: terminate Java PID %d failed: %v", pid, killErr)
				}
			}
		}
	}
	for _, port := range ports {
		if dirErr == nil {
			appendLocalServerLog(serverDir, fmt.Sprintf("[%s] 客户端关闭，强制终止本地服务端口 %d 和 Redis 端口 %d", time.Now().Format(time.RFC3339), port, port+100))
		}
		_, pids, err := localServerManagedPortState(port)
		if err != nil {
			log.Printf("local server shutdown: inspect ports %d and %d failed: %v", port, port+100, err)
			continue
		}
		for _, pid := range pids {
			if pid == os.Getpid() {
				log.Printf("local server shutdown: skip integration process PID %d for port %d", pid, port)
				continue
			}
			process, findErr := os.FindProcess(pid)
			if findErr != nil {
				log.Printf("local server shutdown: locate PID %d failed: %v", pid, findErr)
				continue
			}
			if killErr := process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) && !errors.Is(killErr, syscall.ESRCH) {
				log.Printf("local server shutdown: terminate PID %d failed: %v", pid, killErr)
			}
		}
		if err := waitLocalServerManagedPortsReleased(port, 5*time.Second); err != nil {
			log.Printf("local server shutdown: %v", err)
		}
	}
}

func localServerStartEnvironment(port int) []string {
	overrides := map[string]string{
		"CHAT_HTTP_HOST":   "http://127.0.0.1",
		"CHAT_HTTP_PORT":   strconv.Itoa(port),
		"REDIS_DATA_PORT":  strconv.Itoa(port + 100),
		"REDIS_EVENT_PORT": strconv.Itoa(port + 100),
	}
	vertexEnable := false
	for _, key := range []string{
		"VERTEX_TOKEN_EXCHANGE_APP_ID",
		"VERTEX_TOKEN_EXCHANGE_REMOTE",
		"VERTEX_PROJECT_ID",
		"VERTEX_TOKEN_URI",
		"VERTEX_TOKEN_KEY",
	} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			vertexEnable = true
			break
		}
	}
	if vertexEnable {
		overrides["VERTEX_ENABLE"] = "true"
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		key, _, ok := strings.Cut(entry, "=")
		overridden := false
		if ok {
			for overrideKey := range overrides {
				if key == overrideKey || (runtime.GOOS == "windows" && strings.EqualFold(key, overrideKey)) {
					overridden = true
					break
				}
			}
		}
		if !overridden {
			env = append(env, entry)
		}
	}
	for _, key := range []string{"CHAT_HTTP_HOST", "CHAT_HTTP_PORT", "REDIS_DATA_PORT", "REDIS_EVENT_PORT"} {
		env = append(env, key+"="+overrides[key])
	}
	if vertexEnable {
		env = append(env, "VERTEX_ENABLE="+overrides["VERTEX_ENABLE"])
	}
	return env
}

func handleLocalServerStart(w http.ResponseWriter, r *http.Request) {
	if !isLocalManagementRequest(r) {
		localServerError(w, http.StatusForbidden, "仅允许本机启动本地服务")
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload localServerStartRequest
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
			localServerError(w, http.StatusBadRequest, "启动参数不是有效 JSON")
			return
		}
	}
	if payload.Port == 0 {
		payload.Port = localServerDefaultPort
	}
	if payload.Port < 1 || payload.Port > 65435 {
		localServerError(w, http.StatusBadRequest, "本地服务端口必须是 1–65435 的整数，以便端口 +100 不超过 65535")
		return
	}
	if payload.PreviousPort < 0 || payload.PreviousPort > 65435 {
		localServerError(w, http.StatusBadRequest, "原本地服务端口必须是 1–65435 的整数")
		return
	}
	serverDir, err := prepareLocalServerFiles()
	if err != nil {
		localServerError(w, http.StatusServiceUnavailable, err.Error())
		return
	}

	localServerLifecycleMu.Lock()
	defer localServerLifecycleMu.Unlock()
	servicePorts := []int{payload.Port, payload.PreviousPort}
	for startedPort := range localServerStartedPorts {
		servicePorts = append(servicePorts, startedPort)
	}
	for startingPort := range localServerStarting {
		if localServerStarting[startingPort] {
			servicePorts = append(servicePorts, startingPort)
			localServerJSON(w, http.StatusAccepted, map[string]any{
				"status": 0,
				"data":   map[string]any{"starting": true, "port": payload.Port},
			})
			return
		}
	}
	if payload.StartIfFree {
		occupiedPorts, _, stateErr := localServerManagedPortsState([]int{payload.Port})
		if stateErr != nil {
			localServerError(w, http.StatusInternalServerError, stateErr.Error())
			return
		}
		javaProcessesByPort, processErr := localServerJavaProcessPorts(serverDir)
		if processErr != nil {
			localServerError(w, http.StatusInternalServerError, processErr.Error())
			return
		}
		activeServicePorts := make([]int, 0, len(javaProcessesByPort))
		for activePort := range javaProcessesByPort {
			activeServicePorts = append(activeServicePorts, activePort)
		}
		sort.Ints(activeServicePorts)
		if len(occupiedPorts) > 0 || len(activeServicePorts) > 0 {
			appendLocalServerLog(serverDir, fmt.Sprintf("\n[%s] 应用启动时检测到本地服务端口已占用，跳过自动启动，不终止占用进程。", time.Now().Format(time.RFC3339)))
			data := localServerPaths(serverDir, payload.Port)
			data["alreadyRunning"] = true
			data["occupied"] = true
			data["occupiedPorts"] = occupiedPorts
			data["activeServicePorts"] = activeServicePorts
			localServerJSON(w, http.StatusOK, map[string]any{"status": 0, "data": data})
			return
		}
	} else if err := forceStopLocalServerTargets(serverDir, servicePorts, nil); err != nil {
		localServerError(w, http.StatusConflict, err.Error())
		return
	}
	clear(localServerStartedPorts)
	appendLocalServerLog(serverDir, fmt.Sprintf("\n[%s] 正在通过 %s 启动服务，服务端口: %d，Redis 端口: %d", time.Now().Format(time.RFC3339), filepath.Join(serverDir, "start.sh"), payload.Port, payload.Port+100))
	if err := startLocalServerProcess(serverDir, payload.Port); err != nil {
		localServerError(w, http.StatusInternalServerError, err.Error())
		return
	}
	localServerStartedPorts[payload.Port] = struct{}{}
	data := localServerPaths(serverDir, payload.Port)
	data["starting"] = true
	localServerJSON(w, http.StatusAccepted, map[string]any{"status": 0, "data": data})
}
