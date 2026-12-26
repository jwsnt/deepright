package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"connect/sharedutil"
)

// Integration can be started by a launcher or GUI session whose PATH does not
// contain the user's Python or Homebrew directories. Resolve commands from the
// user's current shell environment first, then fall back to the service PATH.
// A failed lookup is deliberately not cached so an install completed by a cmd
// task becomes visible to the next dependency check without a restart.
var (
	integrationUserEnvironmentPathFn = integrationUserEnvironmentPath
	integrationServiceLookPathFn     = exec.LookPath
)

var (
	integrationUserShellEnvironmentOnce sync.Once
	integrationUserShellEnvironmentMu   sync.RWMutex
	integrationUserShellEnvironment     map[string]string
)

const defaultIntegrationUserEnvironmentRefreshInterval = 30 * time.Second

// integrationUserEnvironmentLookup resolves variables inherited by Integration
// first, then variables exported by the current user's interactive shell. GUI
// launches on macOS and Linux services may not inherit variables from the
// user's shell startup files.
func integrationUserEnvironmentLookup(name string) (string, bool) {
	if value, exists := os.LookupEnv(name); exists {
		return value, true
	}
	return integrationUserShellEnvironmentLookup(name)
}

func integrationUserShellEnvironmentLookup(name string) (string, bool) {
	value, exists := integrationUserShellEnvironmentSnapshot()[name]
	return value, exists
}

func integrationUserShellEnvironmentSnapshot() map[string]string {
	integrationUserShellEnvironmentOnce.Do(func() {
		values, err := loadIntegrationUserShellEnvironment()
		if err != nil {
			log.Printf("[integration] load exported user shell environment failed: %v", err)
			values = map[string]string{}
		}
		integrationUserShellEnvironmentMu.Lock()
		integrationUserShellEnvironment = values
		integrationUserShellEnvironmentMu.Unlock()
	})
	integrationUserShellEnvironmentMu.RLock()
	defer integrationUserShellEnvironmentMu.RUnlock()
	values := make(map[string]string, len(integrationUserShellEnvironment))
	for name, value := range integrationUserShellEnvironment {
		values[name] = value
	}
	return values
}

func refreshIntegrationUserShellEnvironment() (bool, error) {
	integrationUserShellEnvironmentSnapshot()
	values, err := loadIntegrationUserShellEnvironment()
	if err != nil {
		return false, err
	}
	integrationUserShellEnvironmentMu.Lock()
	changed := !sameIntegrationEnvironment(integrationUserShellEnvironment, values)
	integrationUserShellEnvironment = values
	integrationUserShellEnvironmentMu.Unlock()
	return changed, nil
}

func sameIntegrationEnvironment(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for name, value := range left {
		other, exists := right[name]
		if !exists || other != value {
			return false
		}
	}
	return true
}

func integrationUserEnvironmentRefreshInterval() time.Duration {
	raw, path, err := readIntegrationStartupConfigRaw()
	if err != nil {
		log.Printf("[env] read config/config.json failed for env.interval: %v; using %s", err, defaultIntegrationUserEnvironmentRefreshInterval)
		return defaultIntegrationUserEnvironmentRefreshInterval
	}
	settingsRaw, exists := raw["env"]
	if !exists {
		return defaultIntegrationUserEnvironmentRefreshInterval
	}
	settings, ok := settingsRaw.(map[string]interface{})
	if !ok || settings == nil {
		log.Printf("[env] config/config.json env must be an object; using %s", defaultIntegrationUserEnvironmentRefreshInterval)
		return defaultIntegrationUserEnvironmentRefreshInterval
	}
	intervalRaw, exists := settings["interval"]
	if !exists {
		return defaultIntegrationUserEnvironmentRefreshInterval
	}
	interval, ok := intervalRaw.(json.Number)
	if !ok {
		log.Printf("[env] config/config.json env.interval in %s must be a positive integer in seconds; using %s", path, defaultIntegrationUserEnvironmentRefreshInterval)
		return defaultIntegrationUserEnvironmentRefreshInterval
	}
	seconds, err := interval.Int64()
	if err != nil || seconds <= 0 || seconds > int64((1<<63-1)/int64(time.Second)) {
		log.Printf("[env] config/config.json env.interval in %s must be a positive integer in seconds; using %s", path, defaultIntegrationUserEnvironmentRefreshInterval)
		return defaultIntegrationUserEnvironmentRefreshInterval
	}
	return time.Duration(seconds) * time.Second
}

func startIntegrationUserEnvironmentRefresh(ctx context.Context, refreshDependents func()) {
	if ctx == nil {
		return
	}
	go func() {
		integrationUserShellEnvironmentSnapshot()
		interval := integrationUserEnvironmentRefreshInterval()
		log.Printf("[env] user shell environment refresh started (interval=%s)", interval)
		timer := time.NewTimer(interval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				changed, err := refreshIntegrationUserShellEnvironment()
				if err != nil {
					log.Printf("[env] refresh exported user shell environment failed: %v", err)
				} else if changed {
					log.Printf("[env] exported user shell environment changed; reloading dependent MCP configuration")
					if refreshDependents != nil {
						refreshDependents()
					}
				}
				interval = integrationUserEnvironmentRefreshInterval()
				timer.Reset(interval)
			}
		}
	}()
}

func loadIntegrationUserShellEnvironment() (map[string]string, error) {
	command, args, commandErr := integrationUserShellEnvironmentCommand()
	if commandErr != nil {
		return nil, commandErr
	}
	if command == "" {
		return map[string]string{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, command, args...).Output()
	if err != nil {
		return nil, err
	}
	const marker = "__DEEPRIGHT_USER_ENV_BEGIN__"
	if markerIndex := bytes.Index(output, []byte(marker)); markerIndex >= 0 {
		output = output[markerIndex+len(marker):]
	}
	output = bytes.TrimLeft(output, "\r\n")
	values := make(map[string]string)
	for _, entry := range bytes.Split(output, []byte{0}) {
		separator := bytes.IndexByte(entry, '=')
		if separator <= 0 {
			continue
		}
		name := string(entry[:separator])
		if strings.ContainsAny(name, "\r\n\x00") {
			continue
		}
		values[name] = string(entry[separator+1:])
	}
	return values, nil
}

func integrationUserShellEnvironmentCommand() (string, []string, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return "", nil, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, fmt.Errorf("resolve user home directory: %w", err)
	}
	if strings.TrimSpace(home) == "" {
		return "", nil, fmt.Errorf("resolve user home directory: home directory is empty")
	}
	username, shell := integrationUserLoginShell(home)
	if shell == "" {
		return "", nil, fmt.Errorf("cannot determine the current user's login shell")
	}
	const dumpShellEnvironment = `printf '\n__DEEPRIGHT_USER_ENV_BEGIN__\n'; /usr/bin/env -0`
	args, ok := integrationLoginShellArgs(shell, dumpShellEnvironment)
	if !ok {
		return "", nil, fmt.Errorf("unsupported current-user login shell %q", shell)
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		if username == "" {
			return "", nil, fmt.Errorf("cannot determine Linux runtime user for the current-user login shell")
		}
		return "runuser", append([]string{"-u", username, "--", "env", "HOME=" + home, "USER=" + username, "LOGNAME=" + username, shell}, args...), nil
	}
	return shell, args, nil
}

// integrationUserLoginShell uses the account's configured shell instead of
// assuming that every macOS user uses zsh or every Linux user uses bash.
func integrationUserLoginShell(home string) (string, string) {
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		username := strings.TrimSpace(os.Getenv("DEEPRIGHT_RUNTIME_USER"))
		if username == "" {
			username = filepath.Base(filepath.Clean(home))
		}
		if shell := integrationAccountLoginShell(username); shell != "" {
			return username, shell
		}
		return username, ""
	}

	username := ""
	if currentUser, userErr := osuserCurrent(); userErr == nil {
		username = currentUser
	}
	if shell := integrationAccountLoginShell(username); shell != "" {
		return username, shell
	}
	if shell := integrationExecutableShell(os.Getenv("SHELL")); shell != "" {
		return username, shell
	}
	switch runtime.GOOS {
	case "darwin":
		return username, "/bin/zsh"
	case "linux":
		return username, "/bin/bash"
	default:
		return username, ""
	}
}

func integrationExecutableShell(candidate string) string {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" || !filepath.IsAbs(candidate) {
		return ""
	}
	info, err := os.Stat(candidate)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return ""
	}
	return candidate
}

func integrationAccountLoginShell(username string) string {
	username = strings.TrimSpace(username)
	if username == "" {
		return ""
	}
	var output []byte
	var err error
	switch runtime.GOOS {
	case "darwin":
		output, err = exec.Command("dscl", ".", "-read", "/Users/"+username, "UserShell").Output()
		if err == nil {
			for _, line := range strings.Split(string(output), "\n") {
				if strings.HasPrefix(line, "UserShell:") {
					return integrationExecutableShell(strings.TrimSpace(strings.TrimPrefix(line, "UserShell:")))
				}
			}
		}
	case "linux":
		output, err = exec.Command("getent", "passwd", username).Output()
		if err == nil {
			fields := strings.Split(strings.TrimSpace(string(output)), ":")
			if len(fields) >= 7 {
				return integrationExecutableShell(fields[6])
			}
		}
	}
	return ""
}

func integrationLoginShellArgs(shell, command string) ([]string, bool) {
	switch strings.ToLower(filepath.Base(shell)) {
	case "zsh":
		return []string{"-l", "-i", "-c", command}, true
	case "bash":
		// A Bash login shell reads the login profile, but does not itself
		// guarantee that ~/.bashrc is sourced. Read it explicitly so exports
		// placed there are visible even when the login profile omits it.
		bashCommand := `if [ -r "$HOME/.bashrc" ]; then . "$HOME/.bashrc" >/dev/null 2>&1; fi; ` + command
		return []string{"--login", "-i", "-c", bashCommand}, true
	case "fish":
		return []string{"--login", "--interactive", "--command", command}, true
	case "sh", "dash", "ash", "ksh", "mksh":
		profileCommand := `if [ -r "$HOME/.profile" ]; then . "$HOME/.profile" >/dev/null 2>&1; fi; ` + command
		return []string{"-i", "-c", profileCommand}, true
	case "csh", "tcsh":
		return []string{"-l", "-i", "-c", command}, true
	default:
		return nil, false
	}
}

func osuserCurrent() (string, error) {
	current, err := user.Current()
	if err != nil {
		return "", err
	}
	return current.Username, nil
}

// integrationEnvironmentWithUserShell gives external commands the environment
// inherited by Integration plus any missing variables exported by the user's
// configured login shell. The shell snapshot is cached for this process.
func integrationEnvironmentWithUserShell() []string {
	base := sharedutil.CurrentEnvironmentWithSystemPath()
	shellEnvironment := integrationUserShellEnvironmentSnapshot()
	environment := make(map[string]string, len(base)+len(shellEnvironment))
	for _, entry := range base {
		separator := strings.IndexByte(entry, '=')
		if separator <= 0 {
			continue
		}
		environment[entry[:separator]] = entry[separator+1:]
	}
	for name, value := range shellEnvironment {
		if _, exists := environment[name]; !exists {
			environment[name] = value
		}
	}
	if userPath := strings.TrimSpace(shellEnvironment["PATH"]); userPath != "" {
		pathKey := integrationEnvironmentPathKey(environment)
		if pathKey == "" {
			pathKey = "PATH"
		}
		environment[pathKey] = mergeIntegrationEnvironmentPaths(userPath, environment[pathKey])
	}
	if userPath := strings.TrimSpace(os.Getenv("DEEPRIGHT_USER_PATH")); userPath != "" {
		pathKey := integrationEnvironmentPathKey(environment)
		if pathKey == "" {
			pathKey = "PATH"
		}
		environment[pathKey] = mergeIntegrationEnvironmentPaths(userPath, environment[pathKey])
	}
	keys := make([]string, 0, len(environment))
	for key := range environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+environment[key])
	}
	return result
}

func integrationEnvironmentPathKey(environment map[string]string) string {
	for key := range environment {
		if strings.EqualFold(key, "PATH") {
			return key
		}
	}
	return ""
}

func mergeIntegrationEnvironmentPaths(preferred, fallback string) string {
	values := make([]string, 0)
	seen := make(map[string]struct{})
	for _, value := range []string{preferred, fallback} {
		for _, directory := range filepath.SplitList(value) {
			directory = strings.TrimSpace(directory)
			if directory == "" {
				continue
			}
			key := directory
			if runtime.GOOS == "windows" {
				key = strings.ToLower(key)
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			values = append(values, directory)
		}
	}
	return strings.Join(values, string(os.PathListSeparator))
}

func integrationCommandLookPath(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", exec.ErrNotFound
	}
	if filepath.Base(name) != name {
		return integrationServiceLookPathFn(name)
	}
	for _, directory := range filepath.SplitList(integrationUserEnvironmentPathFn()) {
		directory = strings.TrimSpace(directory)
		if directory == "" {
			continue
		}
		candidate := filepath.Join(directory, name)
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return candidate, nil
		}
	}
	return integrationServiceLookPathFn(name)
}

func integrationUserEnvironmentPath() string {
	if path := strings.TrimSpace(os.Getenv("DEEPRIGHT_USER_PATH")); path != "" {
		return path
	}
	path, _ := integrationUserShellEnvironmentLookup("PATH")
	return path
}
