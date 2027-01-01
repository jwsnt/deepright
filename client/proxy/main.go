package main

import (
	"agent-scanner/agentcore"
	"archive/zip"
	"bytes"

	"connect/connectsvc"
	"connect/logretention"
	"connect/sandboxstate"
	"connect/skillstate"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"knowledge/knowledgecore"
	"log"
	"math"

	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtimepaths"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"database/sql"

	"connect/pluginlog"
	"connect/sharedutil"
	_ "github.com/glebarez/go-sqlite"
	"github.com/robfig/cron/v3"
	tokenconsume "proxy/consume"
	"proxy/eventlog"
	"skill-scanner/skillscore"
	"static-server/server"
)

type CmdRequest = sharedutil.CmdRequest
type KillRequest = sharedutil.KillRequest
type CmdResponse = sharedutil.CmdResponse
type KillResponse = sharedutil.KillResponse

const (
	defaultUpstreamHost             = "https://www.deepright.cn"
	proxyServicePort                = 8080
	seedreamProviderName            = "seedream"
	seedreamInternalSkillName       = "__internal_seedream"
	legacySeedreamSkillName         = "image-seedream"
	seedreamDefaultURL              = "https://ark.cn-beijing.volces.com/api/v3/images/generations"
	seedreamDefaultModelMultiOutput = "doubao-seedream-4.5"
	seedreamSkillDescription        = "文生图、单图/多图生图。凭据自动获取，支持自定义尺寸/数量/返回格式"
)

// findAgent searches an Agent slice for one matching agentID.
func findAgent(agents []Agent, agentID string) *Agent {
	for i := range agents {
		if agents[i].AgentID == agentID {
			return &agents[i]
		}
	}
	return nil
}

// ═══════════════════════════════════════════════════════════════════════════
// Skill & Agent metadata (inlined from agent module)
// ═══════════════════════════════════════════════════════════════════════════

type Skill = agentcore.Skill
type Agent = agentcore.Agent
type AgentOutput = agentcore.Output
type pluginActionResponse = connectsvc.PluginActionResponse
type pluginStatusResponse = connectsvc.PluginStatusResponse

type connectMetaConfigListItem = connectsvc.MetaConfig

func detectTerminal() string { return agentcore.DetectTerminal() }

func resolveExecutablePath(path string) string { return agentcore.ResolveExecutablePath(path) }

func detectGit() string { return agentcore.DetectGit() }

func detectPython3() string { return agentcore.DetectPython3() }

func detectRequiredInstallApps() []string {
	apps := agentcore.DetectRequiredInstallApps()
	if detectPython3() == "" {
		return mergeInstallApps(apps, "python3")
	}
	return apps
}

func mergeInstallApps(base []string, extras ...string) []string {
	return agentcore.MergeInstallApps(base, extras...)
}

func detectGateway() string { return agentcore.DetectGateway() }

func detectSys() string { return agentcore.DetectSys() }

func generateDeviceID() string { return agentcore.GenerateDeviceID() }

func flushAgentCache() { agentcore.FlushCache() }

var proxyInstallAppPlatformKeyFn = proxyInstallAppPlatformKey

func proxyInstallAppPlatformKey() string {
	switch runtime.GOOS {
	case "darwin":
		return "mac"
	case "windows":
		return "wsl"
	case "linux":
		if proxyInstallAppIsWSL() {
			return "wsl"
		}
		return "linux"
	default:
		return ""
	}
}

func proxyInstallAppIsWSL() bool {
	if strings.TrimSpace(os.Getenv("WSL_DISTRO_NAME")) != "" {
		return true
	}
	if strings.TrimSpace(os.Getenv("WSL_INTEROP")) != "" {
		return true
	}
	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(data)), "microsoft")
}

func proxyAppendInstallApps(base []string, raw interface{}) []string {
	switch value := raw.(type) {
	case nil:
		return base
	case string:
		return mergeInstallApps(base, value)
	case []string:
		for _, item := range value {
			base = mergeInstallApps(base, item)
		}
	case []interface{}:
		for _, item := range value {
			text := strings.TrimSpace(fmt.Sprint(item))
			if text == "" || text == "<nil>" {
				continue
			}
			base = mergeInstallApps(base, text)
		}
	case map[string]interface{}:
		for _, key := range []string{"linux", "wsl", "mac"} {
			base = proxyAppendInstallApps(base, value[key])
		}
	default:
		text := strings.TrimSpace(fmt.Sprint(value))
		if text == "" || text == "<nil>" {
			return base
		}
		base = mergeInstallApps(base, text)
	}
	return base
}

func proxyInstallAppsFromConfigValue(raw interface{}, platform string) []string {
	platform = strings.ToLower(strings.TrimSpace(platform))
	if value, ok := raw.(map[string]interface{}); ok {
		if platform != "" {
			return proxyAppendInstallApps(nil, value[platform])
		}
		return proxyAppendInstallApps(nil, value)
	}
	return proxyAppendInstallApps(nil, raw)
}

const proxyInstallAppCacheTTL = 5 * time.Minute

type proxyInstallAppCacheEntry struct {
	installed bool
	expiresAt time.Time
}

var proxyInstallAppAvailabilityCache struct {
	mu    sync.Mutex
	items map[string]proxyInstallAppCacheEntry
}

var proxyInstallAppNowFn = time.Now
var proxyInstallAppLookPathFn = exec.LookPath
var proxyInstallAppStatFn = os.Stat
var proxyInstallAppUserHomeDirFn = os.UserHomeDir
var proxyInstallAppDetectorFn = proxyDetectInstallAppInstalled

func proxyResetInstallAppAvailabilityCache() {
	proxyInstallAppAvailabilityCache.mu.Lock()
	proxyInstallAppAvailabilityCache.items = nil
	proxyInstallAppAvailabilityCache.mu.Unlock()
}

func proxyInstallAppCacheKey(name string) string {
	return proxyInstallAppPlatformKeyFn() + "|" + strings.ToLower(strings.TrimSpace(name))
}

func proxyInstallAppNameVariants(name string) []string {
	variants := make([]string, 0, 8)
	seen := make(map[string]struct{})
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		variants = append(variants, value)
	}

	name = strings.TrimSpace(name)
	add(name)
	lower := strings.ToLower(name)
	add(lower)
	add(strings.ReplaceAll(lower, " ", ""))
	add(strings.ReplaceAll(lower, " ", "-"))
	add(strings.ReplaceAll(lower, " ", "_"))
	return variants
}

func proxyInstallAppCommandCandidates(name string) []string {
	candidates := proxyInstallAppNameVariants(name)
	if runtime.GOOS == "windows" {
		base := append([]string(nil), candidates...)
		for _, candidate := range base {
			if !strings.HasSuffix(strings.ToLower(candidate), ".exe") {
				candidates = append(candidates, candidate+".exe")
			}
		}
	}
	return candidates
}

func proxyResolveExecutableFromPaths(paths []string) string {
	for _, candidate := range paths {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if resolved := resolveExecutablePath(candidate); resolved != "" {
			return resolved
		}
	}
	return ""
}

func proxyResolveExecutableFromGlobs(patterns []string) string {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		if resolved := proxyResolveExecutableFromPaths(matches); resolved != "" {
			return resolved
		}
	}
	return ""
}

func proxyInstallAppCommonExecutablePaths(name string) []string {
	platform := proxyInstallAppPlatformKeyFn()
	if platform != "mac" && platform != "linux" {
		return nil
	}
	candidates := proxyInstallAppCommandCandidates(name)
	if len(candidates) == 0 {
		return nil
	}

	baseDirs := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	homeDir, _ := proxyInstallAppUserHomeDirFn()
	homeDir = strings.TrimSpace(homeDir)
	if homeDir != "" {
		baseDirs = append(baseDirs,
			filepath.Join(homeDir, ".local", "bin"),
			filepath.Join(homeDir, ".local", "node", "bin"),
			filepath.Join(homeDir, "bin"),
			filepath.Join(homeDir, ".npm-global", "bin"),
			filepath.Join(homeDir, ".volta", "bin"),
			filepath.Join(homeDir, ".fnm", "current", "bin"),
			filepath.Join(homeDir, ".n", "bin"),
		)
	}

	paths := make([]string, 0, len(baseDirs)*len(candidates))
	for _, dir := range baseDirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		for _, candidate := range candidates {
			paths = append(paths, filepath.Join(dir, candidate))
		}
	}
	return paths
}

func proxyInstallAppCommonExecutableGlobs(name string) []string {
	platform := proxyInstallAppPlatformKeyFn()
	if platform != "mac" && platform != "linux" {
		return nil
	}
	candidates := proxyInstallAppCommandCandidates(name)
	if len(candidates) == 0 {
		return nil
	}

	homeDir, _ := proxyInstallAppUserHomeDirFn()
	homeDir = strings.TrimSpace(homeDir)
	if homeDir == "" {
		return nil
	}

	patterns := make([]string, 0, len(candidates)*4)
	for _, candidate := range candidates {
		patterns = append(patterns,
			filepath.Join(homeDir, ".nvm", "versions", "node", "*", "bin", candidate),
			filepath.Join(homeDir, ".asdf", "installs", "nodejs", "*", "bin", candidate),
			filepath.Join(homeDir, ".mise", "installs", "node", "*", "bin", candidate),
			filepath.Join(homeDir, ".local", "share", "fnm", "node-versions", "*", "installation", "bin", candidate),
		)
		if platform == "mac" {
			patterns = append(patterns,
				filepath.Join(homeDir, "Library", "Application Support", "fnm", "node-versions", "*", "installation", "bin", candidate),
			)
		}
	}
	return patterns
}

func proxyFindInstallAppExecutable(name string) string {
	for _, candidate := range proxyInstallAppCommandCandidates(name) {
		path, err := proxyInstallAppLookPathFn(candidate)
		if err != nil {
			continue
		}
		if resolved := resolveExecutablePath(path); resolved != "" {
			return resolved
		}
	}
	if resolved := proxyResolveExecutableFromPaths(proxyInstallAppCommonExecutablePaths(name)); resolved != "" {
		return resolved
	}
	return proxyResolveExecutableFromGlobs(proxyInstallAppCommonExecutableGlobs(name))
}

func proxyInstallAppExists(paths []string) bool {
	for _, candidate := range paths {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		info, err := proxyInstallAppStatFn(candidate)
		if err == nil && info != nil {
			return true
		}
	}
	return false
}

func proxyInstallAppMatchesAnyGlob(patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		if proxyInstallAppExists(matches) {
			return true
		}
	}
	return false
}

func proxyDetectInstallAppInstalled(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if strings.Contains(name, "/") || strings.Contains(name, "\\") {
		return proxyInstallAppExists([]string{name})
	}
	if proxyFindInstallAppExecutable(name) != "" {
		return true
	}

	switch proxyInstallAppPlatformKeyFn() {
	case "mac":
		appNames := proxyInstallAppNameVariants(name)
		paths := make([]string, 0, len(appNames)*4)
		homeDir, _ := proxyInstallAppUserHomeDirFn()
		for _, appName := range appNames {
			paths = append(paths,
				filepath.Join("/Applications", appName),
				filepath.Join("/Applications", appName+".app"),
			)
			if strings.TrimSpace(homeDir) != "" {
				paths = append(paths,
					filepath.Join(homeDir, "Applications", appName),
					filepath.Join(homeDir, "Applications", appName+".app"),
				)
			}
		}
		return proxyInstallAppExists(paths)
	default:
		return false
	}
}

func proxyIsInstallAppInstalled(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	now := proxyInstallAppNowFn()
	key := proxyInstallAppCacheKey(name)

	proxyInstallAppAvailabilityCache.mu.Lock()
	if entry, ok := proxyInstallAppAvailabilityCache.items[key]; ok && now.Before(entry.expiresAt) {
		proxyInstallAppAvailabilityCache.mu.Unlock()
		return entry.installed
	}
	proxyInstallAppAvailabilityCache.mu.Unlock()

	installed := proxyInstallAppDetectorFn(name)

	proxyInstallAppAvailabilityCache.mu.Lock()
	if proxyInstallAppAvailabilityCache.items == nil {
		proxyInstallAppAvailabilityCache.items = make(map[string]proxyInstallAppCacheEntry)
	}
	proxyInstallAppAvailabilityCache.items[key] = proxyInstallAppCacheEntry{
		installed: installed,
		expiresAt: now.Add(proxyInstallAppCacheTTL),
	}
	proxyInstallAppAvailabilityCache.mu.Unlock()
	return installed
}

func proxyFilterMissingInstallApps(apps []string) []string {
	out := make([]string, 0, len(apps))
	for _, app := range apps {
		app = strings.TrimSpace(app)
		if app == "" || proxyIsInstallAppInstalled(app) {
			continue
		}
		out = mergeInstallApps(out, app)
	}
	return out
}

type pooledDB struct {
	mu   sync.Mutex
	path string
	db   *sql.DB
}

var sharedDataDB pooledDB
var sharedEventLogger struct {
	mu     sync.Mutex
	path   string
	logger *eventlog.Logger
}
var proxyLogRetentionManager = logretention.NewManager()

const defaultTaskType = sharedutil.DefaultTaskType

func getDataDB() (*sql.DB, error) {
	path, err := getDataDBPath()
	if err != nil {
		return nil, err
	}

	sharedDataDB.mu.Lock()
	defer sharedDataDB.mu.Unlock()

	if sharedDataDB.db != nil && sharedDataDB.path == path {
		return sharedDataDB.db, nil
	}
	if sharedDataDB.db != nil {
		_ = sharedDataDB.db.Close()
		sharedDataDB.db = nil
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(0)

	sharedDataDB.db = db
	sharedDataDB.path = path
	ensureCronSchema(db)
	return db, nil
}

func getDataDBPath() (string, error) {
	if dbPath := configuredProxyStringValue("db"); dbPath != "" {
		return dbPath, nil
	}
	return knowledgecore.DBPath(proxyAppDir())
}

const proxyPersistentDeviceIDSettingKey = "device_id"

var proxyPersistentSettingsDBOpenFn = proxyPersistentSettingsDBOpen

func readProxyPersistentDeviceID() (string, bool) {
	db, err := proxyPersistentSettingsDBOpenFn()
	if err != nil || ensureProxyPersistentSettingsTable(db) != nil {
		return "", false
	}
	var deviceID string
	err = db.QueryRow(`SELECT value FROM `+proxyPersistentSettingsTable+` WHERE key = ?`, proxyPersistentDeviceIDSettingKey).Scan(&deviceID)
	if err != nil {
		return "", false
	}
	deviceID = strings.TrimSpace(deviceID)
	return deviceID, deviceID != ""
}

func writeProxyPersistentDeviceID(deviceID string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return errors.New("deviceId cannot be empty")
	}
	db, err := proxyPersistentSettingsDBOpenFn()
	if err != nil {
		return fmt.Errorf("open proxy settings database: %w", err)
	}
	if err := ensureProxyPersistentSettingsTable(db); err != nil {
		return fmt.Errorf("initialize proxy settings database: %w", err)
	}
	if _, err := db.Exec(`INSERT INTO `+proxyPersistentSettingsTable+`(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, proxyPersistentDeviceIDSettingKey, deviceID); err != nil {
		return fmt.Errorf("save persisted device ID: %w", err)
	}
	return nil
}

const profileParitySettingsTable = "application_settings"
const profileParitySettingKey = "profile_parity"

func ensureProfileParitySettingsTable(db *sql.DB) error {
	if db == nil {
		return errors.New("settings database is not initialized")
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ` + profileParitySettingsTable + ` (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`)
	return err
}

func readProxyProfileParitySetting() (bool, error) {
	db, err := getDataDB()
	if err != nil {
		return false, err
	}
	var tableExists int
	if err := db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?
	)`, profileParitySettingsTable).Scan(&tableExists); err != nil {
		return false, fmt.Errorf("inspect proxy settings schema: %w", err)
	}
	if tableExists == 0 {
		return false, nil
	}
	var value string
	err = db.QueryRow(`SELECT value FROM `+profileParitySettingsTable+` WHERE key = ?`, profileParitySettingKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) || (err != nil && strings.Contains(strings.ToLower(err.Error()), "no such table")) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(value), "true") || strings.TrimSpace(value) == "1", nil
}

func writeProxyProfileParitySetting(enabled bool) error {
	db, err := getDataDB()
	if err != nil {
		return err
	}
	if err := ensureProfileParitySettingsTable(db); err != nil {
		return err
	}
	value := "0"
	if enabled {
		value = "1"
	}
	_, err = db.Exec(`INSERT INTO `+profileParitySettingsTable+`(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, profileParitySettingKey, value)
	return err
}

func injectProxyProfileParityMetadata(metaMap map[string]interface{}) {
	if metaMap == nil {
		return
	}
	delete(metaMap, profileParitySettingKey)
	enabled, err := readProxyProfileParitySetting()
	if err != nil {
		log.Printf("profile parity setting read failed: %v", err)
		return
	}
	if enabled {
		metaMap[profileParitySettingKey] = true
	}
}

func getEventLogger() (*eventlog.Logger, error) {
	path, err := getDataDBPath()
	if err != nil {
		return nil, err
	}

	sharedEventLogger.mu.Lock()
	defer sharedEventLogger.mu.Unlock()

	if sharedEventLogger.logger != nil && sharedEventLogger.path == path {
		return sharedEventLogger.logger, nil
	}
	if sharedEventLogger.logger != nil {
		_ = sharedEventLogger.logger.Close()
		sharedEventLogger.logger = nil
	}

	logger, err := eventlog.NewLogger(path, 512)
	if err != nil {
		return nil, err
	}
	sharedEventLogger.path = path
	sharedEventLogger.logger = logger
	return logger, nil
}

func startProxyLogRetentionCleanup(ctx context.Context) {
	retentionHours, err := readProxyChatCleanHours()
	if err != nil {
		proxyLogRetentionManager.MarkCheckedWithRetentionHours(0, err)
		return
	}
	path, err := getDataDBPath()
	if err != nil {
		proxyLogRetentionManager.MarkCheckedWithRetentionHours(retentionHours, err)
		return
	}
	proxyLogRetentionManager.StartAsyncWithDBOpener(ctx, retentionHours, func() (*sql.DB, error) {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)
		initChatTable(db)
		return db, nil
	}, log.Printf)
}

func agentExists(agentDir, deviceID, agentID string, ttl time.Duration) bool {
	metadata, err := getAgentOutput(agentDir, deviceID, ttl)
	if err != nil {
		return false
	}
	for _, agent := range metadata.Agents {
		if strings.TrimSpace(agent.AgentID) == strings.TrimSpace(agentID) {
			return true
		}
	}
	return false
}

func normalizeRouterRemoteList(input interface{}) []string {
	switch value := input.(type) {
	case []string:
		out := make([]string, 0, len(value))
		for _, item := range value {
			item = strings.TrimSpace(item)
			if item != "" {
				out = append(out, item)
			}
		}
		return out
	case []interface{}:
		out := make([]string, 0, len(value))
		for _, item := range value {
			text := strings.TrimSpace(fmt.Sprint(item))
			if text != "" && text != "<nil>" {
				out = append(out, text)
			}
		}
		return out
	case string:
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		return []string{value}
	default:
		return nil
	}
}

func readRouterRemoteFromWorkspace(workspace string) []string {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(workspace, "config.json"))
	if err != nil {
		return nil
	}
	var raw struct {
		RouterRemote interface{} `json:"router_remote"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	return normalizeRouterRemoteList(raw.RouterRemote)
}

func readAgentRouterRemote(agentDir, deviceID, agentID string, ttl time.Duration) []string {
	metadata, err := getAgentOutput(agentDir, deviceID, ttl)
	if err != nil {
		return nil
	}
	agent := findAgent(metadata.Agents, agentID)
	if agent == nil {
		return nil
	}
	return readRouterRemoteFromWorkspace(agent.Workspace)
}

func ensureCronSchema(db *sql.DB) {
	if db == nil {
		return
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS task_meta (
			id INTEGER PRIMARY KEY AUTOINCREMENT, cycle INTEGER NOT NULL, raw_time TEXT NOT NULL DEFAULT '', agent_id TEXT NOT NULL,
			chat_id TEXT NOT NULL DEFAULT '', task_type TEXT NOT NULL DEFAULT 'cron', model TEXT NOT NULL,
			thinking INTEGER NOT NULL DEFAULT 0, reasoning_effort TEXT NOT NULL DEFAULT 'medium', capability_enabled INTEGER NOT NULL DEFAULT 0, capability_level TEXT NOT NULL DEFAULT 'base', verify INTEGER NOT NULL DEFAULT 0,
			router_disable INTEGER NOT NULL DEFAULT 1, cron TEXT NOT NULL, content TEXT NOT NULL, response_schema TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE IF NOT EXISTS task_detail (
			id INTEGER PRIMARY KEY AUTOINCREMENT, meta_id INTEGER NOT NULL, exec_time INTEGER NOT NULL, agent_id TEXT NOT NULL,
			chat_id TEXT NOT NULL DEFAULT '', meta_ref TEXT NOT NULL DEFAULT '', task_type TEXT NOT NULL DEFAULT 'cron', model TEXT NOT NULL,
			thinking INTEGER NOT NULL DEFAULT 0, reasoning_effort TEXT NOT NULL DEFAULT 'medium', capability_enabled INTEGER NOT NULL DEFAULT 0, capability_level TEXT NOT NULL DEFAULT 'base', verify INTEGER NOT NULL DEFAULT 0,
			router_disable INTEGER NOT NULL DEFAULT 1, content TEXT NOT NULL, response_schema TEXT NOT NULL DEFAULT '',
			result_content TEXT NOT NULL DEFAULT '', replied_at TEXT NOT NULL DEFAULT '', reply_state TEXT NOT NULL DEFAULT '',
			reply_uuid TEXT NOT NULL DEFAULT '', reply_started_at INTEGER NOT NULL DEFAULT 0, started INTEGER NOT NULL DEFAULT 0,
			UNIQUE(meta_id, exec_time)
		);
		CREATE TABLE IF NOT EXISTS cron_meta_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT, meta_id INTEGER NOT NULL, agent_id TEXT NOT NULL,
			chat_id TEXT NOT NULL DEFAULT '', task_type TEXT NOT NULL DEFAULT 'cron', action TEXT NOT NULL, cycle INTEGER NOT NULL,
			raw_time TEXT NOT NULL DEFAULT '', model TEXT NOT NULL, thinking INTEGER NOT NULL DEFAULT 0,
			reasoning_effort TEXT NOT NULL DEFAULT 'medium', capability_enabled INTEGER NOT NULL DEFAULT 0, capability_level TEXT NOT NULL DEFAULT 'base', verify INTEGER NOT NULL DEFAULT 0, router_disable INTEGER NOT NULL DEFAULT 1,
			cron TEXT NOT NULL DEFAULT '', content TEXT NOT NULL, response_schema TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS cron_detail_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT, detail_id INTEGER NOT NULL, meta_id INTEGER NOT NULL, agent_id TEXT NOT NULL,
			chat_id TEXT NOT NULL DEFAULT '', task_type TEXT NOT NULL DEFAULT 'cron', action TEXT NOT NULL, exec_time INTEGER NOT NULL,
			model TEXT NOT NULL, thinking INTEGER NOT NULL DEFAULT 0, reasoning_effort TEXT NOT NULL DEFAULT 'medium', capability_enabled INTEGER NOT NULL DEFAULT 0, capability_level TEXT NOT NULL DEFAULT 'base',
			verify INTEGER NOT NULL DEFAULT 0, router_disable INTEGER NOT NULL DEFAULT 1, content TEXT NOT NULL,
			response_schema TEXT NOT NULL DEFAULT '', started INTEGER NOT NULL DEFAULT 0, occurred_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS agent_cron_stop (
			agent_id TEXT PRIMARY KEY, enabled INTEGER NOT NULL DEFAULT 0, stopped_at INTEGER NOT NULL DEFAULT 0,
			resume_from INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL DEFAULT 0
		);
		CREATE INDEX IF NOT EXISTS idx_detail_agent_chat_time_type ON task_detail(agent_id, chat_id, exec_time, task_type);
		CREATE INDEX IF NOT EXISTS idx_meta_agent_raw_time_id ON task_meta(agent_id, raw_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_meta_model_raw_time_id ON task_meta(model, raw_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_meta_cycle_raw_time_id ON task_meta(cycle, raw_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_meta_agent_model_cycle_raw_time_id ON task_meta(agent_id, model, cycle, raw_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_detail_agent_exec_time_id ON task_detail(agent_id, exec_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_detail_model_exec_time_id ON task_detail(model, exec_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_detail_status_exec_time_id ON task_detail(started, exec_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_detail_reply_dispatch ON task_detail(reply_state, started, exec_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_detail_agent_model_status_exec_time_id ON task_detail(agent_id, model, started, exec_time DESC, id DESC);
		CREATE INDEX IF NOT EXISTS idx_detail_meta_status ON task_detail(meta_id, started);
		CREATE INDEX IF NOT EXISTS idx_meta_agent ON task_meta(agent_id);
		CREATE INDEX IF NOT EXISTS idx_cron_meta_log_agent_chat_time ON cron_meta_log(agent_id, chat_id, created_at);
		CREATE INDEX IF NOT EXISTS idx_cron_meta_log_meta_time ON cron_meta_log(meta_id, created_at);
		CREATE INDEX IF NOT EXISTS idx_cron_detail_log_agent_chat_time ON cron_detail_log(agent_id, chat_id, occurred_at);
		CREATE INDEX IF NOT EXISTS idx_cron_detail_log_meta_time ON cron_detail_log(meta_id, occurred_at);
		CREATE INDEX IF NOT EXISTS idx_cron_detail_log_detail_time ON cron_detail_log(detail_id, occurred_at);
	`); err != nil {
		log.Printf("[cron] ensure schema create failed: %v", err)
	}
	if _, err := db.Exec(`UPDATE task_detail SET reply_state = 'unknown' WHERE task_type != 'cron' AND started = 3 AND replied_at = '' AND reply_state = ''`); err != nil {
		log.Printf("[cron] quarantine completion replies failed: %v", err)
	}
}

func getAgentOutput(root string, deviceID string, ttl time.Duration) (*AgentOutput, error) {
	output, err := agentcore.GetOutputForApp(root, ".", deviceID, ttl)
	if err != nil {
		return nil, err
	}
	cloned := *output
	hydrateAgentOutput(&cloned, "")
	if err := syncProxyKnowledgeOutput(&cloned, root); err != nil {
		return nil, err
	}
	cloned.Plugins = detectPluginKeys()
	return &cloned, nil
}

func getAgentOutputForChat(root string, deviceID string, ttl time.Duration, chatID string) (*AgentOutput, error) {
	output, err := agentcore.GetOutputForAppAndChat(root, ".", deviceID, ttl, chatID)
	if err != nil {
		return nil, err
	}
	cloned := *output
	hydrateAgentOutput(&cloned, chatID)
	if err := applyChatSkillState(&cloned, chatID); err != nil {
		return nil, err
	}
	if err := syncProxyKnowledgeOutput(&cloned, root); err != nil {
		return nil, err
	}
	cloned.Plugins = detectPluginKeys()
	return &cloned, nil
}

// proxyApplicationDataDir resolves the application data root from the Agent
// root. Agent workspaces live at <dir>/agent/<agentId>.
func proxyApplicationDataDir(agentDir string) string {
	agentDir = strings.TrimSpace(agentDir)
	if agentDir == "" {
		return ""
	}
	absAgentDir, err := filepath.Abs(agentDir)
	if err != nil {
		return ""
	}
	parent := filepath.Dir(filepath.Clean(absAgentDir))
	if parent == "." || parent == absAgentDir {
		return ""
	}
	return parent
}

func injectProxyApplicationDataDirMetadata(metaMap map[string]interface{}, agentDir string) {
	if metaMap == nil {
		return
	}
	delete(metaMap, "dir")
	if dir := proxyApplicationDataDir(agentDir); dir != "" {
		metaMap["dir"] = dir
	}
}

func proxyKnowledgeRoot(agentDir string) (string, error) {
	resolvedAgentDir, err := resolveAgentDir(agentDir)
	if err != nil {
		return "", fmt.Errorf("resolve agent-dir for knowledge: %w", err)
	}
	return filepath.Join(filepath.Dir(resolvedAgentDir), "knowledge"), nil
}

func proxyKnowledgeDirForAgent(agentDir, agentID string) (string, error) {
	root, err := proxyKnowledgeRoot(agentDir)
	if err != nil {
		return "", err
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return root, nil
	}
	return filepath.Join(root, agentID), nil
}

func proxyKnowledgeLastUpdate(appDir string) int64 {
	db, err := knowledgecore.OpenExistingDB(appDir)
	if err != nil || db == nil {
		return 0
	}
	defer db.Close()
	lastUpdate, err := knowledgecore.GetLastUpdate(db)
	if err != nil {
		return 0
	}
	return lastUpdate
}

func syncProxyKnowledgeOutput(output *AgentOutput, agentDir string) error {
	if output == nil {
		return nil
	}
	root, err := proxyKnowledgeRoot(agentDir)
	if err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		output.Knowledge = nil
		return nil
	}
	lastUpdate := proxyKnowledgeLastUpdate(proxyAppDir())
	if output.Knowledge != nil && output.Knowledge.LastUpdate > lastUpdate {
		lastUpdate = output.Knowledge.LastUpdate
	}
	output.Knowledge = &agentcore.Knowledge{
		Path:       root,
		LastUpdate: lastUpdate,
	}
	return nil
}

func hydrateAgentOutput(output *AgentOutput, chatID string) {
	if output == nil {
		return
	}
	chatID = strings.TrimSpace(chatID)
	seedreamSkill, seedreamEnabled := proxySeedreamSkillDefinition()
	mode := ""
	if chatID != "" {
		if value, err := sandboxModeForSession(chatID); err == nil {
			mode = value
		}
	}
	for i := range output.Agents {
		skills := proxyApplySeedreamSkill(output.Agents[i].Skills, seedreamSkill, seedreamEnabled)
		agentcore.SortSkills(skills)
		output.Agents[i].Skills = skills
		output.Agents[i].Sandbox = mode
	}
}

func injectAgentAutoUpdateDisableMetadata(metaMap map[string]interface{}, output *AgentOutput) {
	if metaMap == nil {
		return
	}
	delete(metaMap, "soul_update_disable")
	delete(metaMap, "user_update_disable")
	if output == nil {
		return
	}
	agentID, _ := metaMap["agentId"].(string)
	agent := findAgent(output.Agents, strings.TrimSpace(agentID))
	if agent == nil {
		return
	}
	if agent.SoulUpdateDisable {
		metaMap["soul_update_disable"] = true
	}
	if agent.UserUpdateDisable {
		metaMap["user_update_disable"] = true
	}
}

func disabledSkillPathsForChat(chatID string) ([]string, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return nil, nil
	}
	db, err := getDataDB()
	if err != nil {
		return nil, err
	}
	return skillstate.ListDisabledPaths(db, chatID)
}

func filterSkillsByDisabledPaths(skills []Skill, disabledPaths []string) []Skill {
	if len(skills) == 0 || len(disabledPaths) == 0 {
		return skills
	}
	filtered := make([]Skill, 0, len(skills))
	for _, skill := range skills {
		if self, inherited := skillstate.DisabledStatus(disabledPaths, skill.Location); self || inherited {
			continue
		}
		filtered = append(filtered, skill)
	}
	return filtered
}

func applyChatSkillState(output *AgentOutput, chatID string) error {
	if output == nil {
		return nil
	}
	disabledPaths, err := disabledSkillPathsForChat(chatID)
	if err != nil || len(disabledPaths) == 0 {
		return err
	}
	for i := range output.Agents {
		output.Agents[i].Skills = filterSkillsByDisabledPaths(output.Agents[i].Skills, disabledPaths)
	}
	return nil
}

func cloneStringAnyMap(src map[string]interface{}) map[string]interface{} {
	if len(src) == 0 {
		return nil
	}
	cloned := make(map[string]interface{}, len(src))
	for k, v := range src {
		cloned[k] = v
	}
	return cloned
}

func normalizeConfiguredProxySkillName(name string) string {
	name = strings.TrimSpace(name)
	switch name {
	case "", legacySeedreamSkillName:
		if name == legacySeedreamSkillName {
			return seedreamInternalSkillName
		}
		return ""
	default:
		return name
	}
}

func applySeedreamTokenDefaults(cfg tokenConfig) tokenConfig {
	cfg = normalizeTokenConfig(cfg)
	if cfg.BaseURL == "" {
		cfg.BaseURL = seedreamDefaultURL
	}
	if cfg.ModelMultiOutput == "" {
		cfg.ModelMultiOutput = seedreamDefaultModelMultiOutput
	}
	return cfg
}

func proxySeedreamTokenConfig(db *sql.DB) (tokenConfig, bool, error) {
	cfg, err := lookupTokenConfigByModel(db, seedreamProviderName)
	if err != nil {
		return tokenConfig{}, false, err
	}
	cfg = applySeedreamTokenDefaults(cfg)
	if cfg.Token == "" || cfg.BaseURL == "" || cfg.ModelMultiOutput == "" {
		return cfg, false, nil
	}
	return cfg, true, nil
}

func proxySeedreamSkillEnabled() bool {
	db, err := getDataDB()
	if err != nil {
		return false
	}
	_, enabled, err := proxySeedreamTokenConfig(db)
	return err == nil && enabled
}

func proxyInternalSkillPath(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	fallback := ""
	for _, configPath := range proxyConfigPaths() {
		baseDir := filepath.Dir(strings.TrimSpace(configPath))
		if baseDir == "" {
			continue
		}
		candidate := filepath.Join(baseDir, "skills", name, "SKILL.md")
		if fallback == "" {
			fallback = candidate
		}
		info, err := os.Stat(candidate)
		if err == nil && info != nil && !info.IsDir() {
			return candidate
		}
	}
	return fallback
}

func proxySeedreamSkillDefinition() (Skill, bool) {
	db, err := getDataDB()
	if err != nil {
		return Skill{}, false
	}
	_, enabled, err := proxySeedreamTokenConfig(db)
	if err != nil || !enabled {
		return Skill{}, false
	}
	return Skill{
		Name:        seedreamInternalSkillName,
		Description: seedreamSkillDescription,
		Location:    proxyInternalSkillPath(seedreamInternalSkillName),
	}, true
}

func proxyApplySeedreamSkill(skills []Skill, seedream Skill, enabled bool) []Skill {
	filtered := make([]Skill, 0, len(skills)+1)
	for _, skill := range skills {
		if strings.TrimSpace(skill.Name) == seedreamInternalSkillName {
			continue
		}
		filtered = append(filtered, skill)
	}
	if enabled {
		filtered = append(filtered, seedream)
	}
	return filtered
}

func readLiveAgentMedia(workspace string) map[string]interface{} {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(workspace, "config.json"))
	if err != nil {
		return nil
	}
	var raw struct {
		Media map[string]interface{} `json:"media"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	return cloneStringAnyMap(raw.Media)
}

func injectLiveAgentMediaIntoAgentList(metaMap map[string]interface{}) map[string]map[string]interface{} {
	agents, ok := metaMap["agents"].([]interface{})
	if !ok || len(agents) == 0 {
		return nil
	}
	mediaByAgentID := make(map[string]map[string]interface{}, len(agents))
	for _, item := range agents {
		agentMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		workspace, _ := agentMap["workspace"].(string)
		media := readLiveAgentMedia(workspace)
		if len(media) == 0 {
			delete(agentMap, "media")
			continue
		}
		agentMap["media"] = media
		if agentID, _ := agentMap["agentId"].(string); strings.TrimSpace(agentID) != "" {
			mediaByAgentID[strings.TrimSpace(agentID)] = cloneStringAnyMap(media)
		}
	}
	if len(mediaByAgentID) == 0 {
		return nil
	}
	return mediaByAgentID
}

func workspaceForAgent(metadata *AgentOutput, agentID string) string {
	agentID = strings.TrimSpace(agentID)
	if metadata == nil || agentID == "" {
		return ""
	}
	for _, agent := range metadata.Agents {
		if strings.TrimSpace(agent.AgentID) == agentID {
			return agent.Workspace
		}
	}
	return ""
}

func attachLiveAgentMedia(agentMap map[string]interface{}, workspace string, fallback map[string]interface{}) {
	if agentMap == nil {
		return
	}
	media := cloneStringAnyMap(fallback)
	if len(media) == 0 {
		media = readLiveAgentMedia(workspace)
	}
	if len(media) == 0 {
		delete(agentMap, "media")
		return
	}
	agentMap["media"] = media
}

func requestChatContext(raw interface{}) (string, string) {
	meta, ok := raw.(map[string]interface{})
	if !ok {
		return "", ""
	}
	agentID, _ := meta["agentId"].(string)
	chatID, _ := meta["chat"].(string)
	return strings.TrimSpace(agentID), strings.TrimSpace(chatID)
}

func selectedAgentMetadata(metadata *AgentOutput, agentID string) map[string]interface{} {
	out := map[string]interface{}{
		"agentId": strings.TrimSpace(agentID),
		"version": "",
		"sandbox": "",
	}
	agentID = strings.TrimSpace(agentID)
	if metadata == nil || agentID == "" {
		return out
	}
	for _, agent := range metadata.Agents {
		if strings.TrimSpace(agent.AgentID) != agentID {
			continue
		}
		raw, err := json.Marshal(agent)
		if err != nil {
			return out
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return map[string]interface{}{
				"agentId": agentID,
				"version": agent.Version,
				"sandbox": agent.Sandbox,
			}
		}
		return out
	}
	return out
}

var proxyPluginKeyCache = struct {
	sync.RWMutex
	keys []string
}{}

func detectPluginKeys() []string {
	proxyPluginKeyCache.RLock()
	keys := append([]string(nil), proxyPluginKeyCache.keys...)
	proxyPluginKeyCache.RUnlock()
	return keys
}

func (p *ProxyServer) pluginMetadataCache() *connectsvc.PluginMetaCache {
	if p == nil {
		return connectsvc.NewPluginMetaCache(120*time.Second, 300*time.Second)
	}
	p.pluginMetaCacheMu.Lock()
	if p.PluginMetaCache == nil {
		p.PluginMetaCache = connectsvc.NewPluginMetaCache(p.PluginRefreshInterval, p.PluginCacheTTL)
	}
	cache := p.PluginMetaCache
	p.pluginMetaCacheMu.Unlock()
	return cache
}

func (p *ProxyServer) refreshPluginMetadata() ([]connectsvc.PluginMetaInfo, error) {
	svc, release, err := p.borrowConnectService()
	if err != nil {
		return nil, err
	}
	defer release()
	items, err := listLocalPluginMeta(svc)
	if err != nil {
		return nil, err
	}
	configs, err := svc.ListMetaConfig(false)
	if err != nil {
		return nil, err
	}
	runtimes := make([]agentcore.PluginRuntime, 0, len(configs))
	for _, item := range configs {
		runtimes = append(runtimes, agentcore.PluginRuntime{Key: strings.TrimSpace(item.Key), Callback: strings.TrimSpace(item.Callback)})
	}
	keys := agentcore.DetectRunningPluginKeys("plugins", runtimes)
	proxyPluginKeyCache.Lock()
	proxyPluginKeyCache.keys = append([]string(nil), keys...)
	proxyPluginKeyCache.Unlock()
	agentcore.SetPluginMetadataSnapshot(keys)
	return items, nil
}

func (p *ProxyServer) getPluginMetadata() ([]connectsvc.PluginMetaInfo, error) {
	return p.pluginMetadataCache().Get(func() ([]connectsvc.PluginMetaInfo, error) {
		return p.refreshPluginMetadata()
	})
}

func (p *ProxyServer) refreshPluginMetadataNow() error {
	_, err := p.pluginMetadataCache().Refresh(func() ([]connectsvc.PluginMetaInfo, error) {
		return p.refreshPluginMetadata()
	})
	return err
}

func (p *ProxyServer) startMetadataRefresh() {
	if p == nil {
		return
	}
	agentcore.UsePluginMetadataSnapshot()
	agentcore.SetPluginMetadataSnapshot(detectPluginKeys())
	agentcore.StartSkillMetadataRefresh(p.AgentDir, p.SkillsRefreshInterval, p.SkillsCacheTTL)
	ctx := context.Background()
	p.pluginMetadataCache().StartRefreshLoop(ctx, func() ([]connectsvc.PluginMetaInfo, error) {
		return p.refreshPluginMetadata()
	})
}

func pluginStarted(key, callback string) bool {
	return agentcore.PluginStarted("plugins", key, callback)
}

func pluginPIDFile(key, callback string) string {
	files := agentcore.PluginPIDFiles("plugins", key, callback)
	if len(files) == 0 {
		return filepath.Join("plugins", strings.TrimSpace(key)+".pid")
	}
	return files[0]
}

// ═══════════════════════════════════════════════════════════════════════════
// Proxy handler
// ═══════════════════════════════════════════════════════════════════════════

// ProxyServer holds the proxy configuration and state.
type ProxyServer struct {
	Host                     string
	hostMu                   sync.RWMutex
	AgentDir                 string
	DefaultDir               string
	DeviceID                 string
	deviceIDMu               sync.RWMutex
	savedDeviceID            string
	refreshDeviceIDFromStore bool
	CacheTTL                 time.Duration
	SiteDir                  string
	ConnectTimeout           time.Duration
	KnowledgeUpdateInterval  time.Duration
	KnowledgeUpdateLock      time.Duration
	Client                   *http.Client
	ConnectCacheTTL          time.Duration
	AutoReply                string
	ConnectService           *connectsvc.Service
	WarningScanRoot          string
	PluginExecTimeout        time.Duration
	PluginRefreshInterval    time.Duration
	PluginCacheTTL           time.Duration
	SkillsRefreshInterval    time.Duration
	SkillsCacheTTL           time.Duration
	PluginMetaCache          *connectsvc.PluginMetaCache
	pluginMetaCacheMu        sync.Mutex
}

func (p *ProxyServer) currentDeviceID() string {
	if p == nil {
		return ""
	}
	if p.refreshDeviceIDFromStore {
		if savedDeviceID, found := readProxyPersistentDeviceID(); found {
			p.setSavedDeviceID(savedDeviceID)
		}
	}
	p.deviceIDMu.Lock()
	deviceID := strings.TrimSpace(p.savedDeviceID)
	if deviceID == "" {
		deviceID = strings.TrimSpace(p.DeviceID)
	}
	if deviceID == "" {
		deviceID = generateDeviceID()
		p.DeviceID = deviceID
	}
	p.deviceIDMu.Unlock()
	return deviceID
}

func (p *ProxyServer) setSavedDeviceID(deviceID string) {
	if p == nil {
		return
	}
	p.deviceIDMu.Lock()
	p.savedDeviceID = strings.TrimSpace(deviceID)
	p.deviceIDMu.Unlock()
}

func (p *ProxyServer) currentHost() string {
	if p == nil {
		return defaultUpstreamHost
	}
	p.hostMu.RLock()
	host := strings.TrimSpace(p.Host)
	p.hostMu.RUnlock()
	if host == "" {
		return defaultUpstreamHost
	}
	return host
}

func (p *ProxyServer) setPersistentHost(host string) (string, error) {
	if p == nil {
		return "", fmt.Errorf("service address is not initialized")
	}
	normalized, err := validateProxyHost(host)
	if err != nil {
		return "", err
	}
	if err := updateProxyStartupConfig(map[string]interface{}{"host": normalized}); err != nil {
		return "", fmt.Errorf("save config/config.json failed: %w", err)
	}
	p.hostMu.Lock()
	p.Host = normalized
	p.hostMu.Unlock()
	return normalized, nil
}

func (p *ProxyServer) resetPersistentHost() (string, error) {
	return p.setPersistentHost(defaultUpstreamHost)
}

// sharedutil.NewProxyClient creates an HTTP client with only connect timeout, no read/total timeout.

func (p *ProxyServer) newConnectService() (*connectsvc.Service, error) {
	if p != nil && p.ConnectService != nil {
		return p.ConnectService, nil
	}
	cacheTTL := p.ConnectCacheTTL
	if cacheTTL <= 0 {
		cacheTTL = 10 * time.Second
	}
	return connectsvc.NewService(connectsvc.Options{
		DBPath:   "data",
		AgentDir: p.AgentDir,
		CacheTTL: cacheTTL,
	})
}

func (p *ProxyServer) borrowConnectService() (*connectsvc.Service, func(), error) {
	if p != nil && p.ConnectService != nil {
		return p.ConnectService, func() {}, nil
	}
	svc, err := p.newConnectService()
	if err != nil {
		return nil, nil, err
	}
	return svc, func() { _ = svc.Close() }, nil
}

func writeConnectError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":  1,
		"content": err.Error(),
	})
}

func normalizeProxyRequestHost(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.Contains(value, ",") {
		value = strings.TrimSpace(strings.Split(value, ",")[0])
	}
	if strings.Contains(value, "://") {
		if parsed, err := url.Parse(value); err == nil {
			value = strings.TrimSpace(parsed.Host)
		}
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	value = strings.TrimPrefix(value, "[")
	value = strings.TrimSuffix(value, "]")
	return strings.ToLower(strings.TrimSpace(value))
}

func proxyRequestAccessHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	for _, candidate := range []string{
		r.Header.Get("X-Forwarded-Host"),
		r.Header.Get("X-Original-Host"),
		r.Host,
		func() string {
			if r.URL == nil {
				return ""
			}
			return r.URL.Host
		}(),
	} {
		if host := normalizeProxyRequestHost(candidate); host != "" {
			return host
		}
	}
	return ""
}

func isProxyLocalManagementRequest(r *http.Request) bool {
	if !sharedutil.IsLocalExecutionRequest(r) {
		return false
	}
	switch proxyRequestAccessHost(r) {
	case "", "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func (p *ProxyServer) HandleHost(w http.ResponseWriter, r *http.Request) {
	type hostRequest struct {
		Host  string `json:"host"`
		Reset bool   `json:"reset"`
	}
	writeJSON := func(statusCode int, payload map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_ = json.NewEncoder(w).Encode(payload)
	}
	writeHost := func(host string) {
		writeJSON(http.StatusOK, map[string]any{"status": 0, "data": map[string]string{"host": host}})
	}
	if !isProxyLocalManagementRequest(r) {
		writeJSON(http.StatusForbidden, map[string]any{"status": 1, "content": "only localhost requests can modify service address"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeHost(p.currentHost())
	case http.MethodDelete:
		host, err := p.resetPersistentHost()
		if err != nil {
			writeJSON(http.StatusInternalServerError, map[string]any{"status": 1, "content": err.Error()})
			return
		}
		writeHost(host)
	case http.MethodPost, http.MethodPut:
		var payload hostRequest
		if r.Body != nil {
			defer r.Body.Close()
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
				writeJSON(http.StatusBadRequest, map[string]any{"status": 1, "content": "invalid JSON body"})
				return
			}
		}
		if raw := strings.TrimSpace(r.URL.Query().Get("host")); raw != "" {
			payload.Host = raw
		}
		if raw := strings.TrimSpace(r.URL.Query().Get("reset")); raw != "" {
			if value, ok := sharedutil.ToBoolValue(raw); ok {
				payload.Reset = value
			}
		}
		if payload.Reset {
			host, err := p.resetPersistentHost()
			if err != nil {
				writeJSON(http.StatusInternalServerError, map[string]any{"status": 1, "content": err.Error()})
				return
			}
			writeHost(host)
			return
		}
		if _, err := validateProxyHost(payload.Host); err != nil {
			writeJSON(http.StatusBadRequest, map[string]any{"status": 1, "content": err.Error()})
			return
		}
		host, err := p.setPersistentHost(payload.Host)
		if err != nil {
			writeJSON(http.StatusInternalServerError, map[string]any{"status": 1, "content": err.Error()})
			return
		}
		writeHost(host)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func queryBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "y", "on":
		return true
	default:
		return false
	}
}

func parseRequiredIntValue(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("integer value is required")
	}
	return strconv.Atoi(raw)
}

const (
	defaultAPICmdTimeout       = 180 * time.Second
	defaultPluginExecTimeoutMs = 600000
)

func initCmdLogTable(db *sql.DB) {
	db.Exec(`CREATE TABLE IF NOT EXISTS cmd_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		agent_id TEXT NOT NULL,
		chat_id TEXT NOT NULL,
		tid TEXT NOT NULL,
		cmd TEXT NOT NULL,
		result TEXT NOT NULL DEFAULT '',
		status INTEGER NOT NULL DEFAULT -1,
		received_at TEXT NOT NULL,
		completed_at TEXT NOT NULL DEFAULT ''
	)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_cmd_agent_chat ON cmd_log(agent_id, chat_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_cmd_agent_chat_time ON cmd_log(agent_id, chat_id, received_at)`)
}

func initKillLogTable(db *sql.DB) {
	db.Exec(`CREATE TABLE IF NOT EXISTS kill_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		agent_id TEXT NOT NULL,
		chat_id TEXT NOT NULL,
		tid TEXT NOT NULL,
		cmd TEXT NOT NULL,
		received_at TEXT NOT NULL,
		completed_at TEXT NOT NULL DEFAULT ''
	)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_kill_agent_chat_time ON kill_log(agent_id, chat_id, received_at)`)
}

func insertCmdLog(agentID, chatID, tid, cmd, receivedAt string) (int64, error) {
	db, err := getDataDB()
	if err != nil {
		return 0, err
	}
	initCmdLogTable(db)
	res, err := db.Exec(`INSERT INTO cmd_log (agent_id, chat_id, tid, cmd, received_at) VALUES (?,?,?,?,?)`,
		agentID, chatID, tid, cmd, receivedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func updateCmdLog(id int64, result string, status int, completedAt string) error {
	if id <= 0 {
		return nil
	}
	db, err := getDataDB()
	if err != nil {
		return err
	}
	initCmdLogTable(db)
	_, err = db.Exec(`UPDATE cmd_log SET result = ?, status = ?, completed_at = ? WHERE id = ?`,
		sharedutil.GzipBase64String(result), status, completedAt, id)
	return err
}

func insertKillLog(agentID, chatID, tid, cmd, receivedAt string) (int64, error) {
	db, err := getDataDB()
	if err != nil {
		return 0, err
	}
	initKillLogTable(db)
	res, err := db.Exec(`INSERT INTO kill_log (agent_id, chat_id, tid, cmd, received_at) VALUES (?,?,?,?,?)`,
		agentID, chatID, tid, cmd, receivedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func updateKillLog(id int64, completedAt string) error {
	if id <= 0 {
		return nil
	}
	db, err := getDataDB()
	if err != nil {
		return err
	}
	initKillLogTable(db)
	_, err = db.Exec(`UPDATE kill_log SET completed_at = ? WHERE id = ?`, completedAt, id)
	return err
}

type activeCmd struct {
	cancel    context.CancelFunc
	cmd       *exec.Cmd
	agentID   string
	chatID    string
	tid       string
	rawCmd    string
	startedAt string
}

var (
	activeCmdMu  sync.Mutex
	activeCmdMap = make(map[string]*activeCmd)
)

func activeCmdKey(agentID, chatID, tid, cmd string) string {
	return agentID + "|" + chatID + "|" + tid + "|" + cmd
}

func registerActiveCmd(cmd *activeCmd) string {
	key := activeCmdKey(cmd.agentID, cmd.chatID, cmd.tid, cmd.rawCmd)
	activeCmdMu.Lock()
	activeCmdMap[key] = cmd
	activeCmdMu.Unlock()
	return key
}

func unregisterActiveCmd(key string) {
	activeCmdMu.Lock()
	delete(activeCmdMap, key)
	activeCmdMu.Unlock()
}

func findActiveCmd(agentID, chatID, tid, rawCmd string) (*activeCmd, string) {
	activeCmdMu.Lock()
	defer activeCmdMu.Unlock()
	if tid != "" {
		key := activeCmdKey(agentID, chatID, tid, rawCmd)
		if ac, ok := activeCmdMap[key]; ok {
			return ac, key
		}
	}
	for key, ac := range activeCmdMap {
		if ac.agentID == agentID && ac.chatID == chatID && ac.rawCmd == rawCmd {
			return ac, key
		}
	}
	var fallback *activeCmd
	var fallbackKey string
	for key, ac := range activeCmdMap {
		if ac.agentID != agentID || ac.chatID != chatID {
			continue
		}
		if fallback != nil {
			return nil, ""
		}
		fallback = ac
		fallbackKey = key
	}
	if fallback != nil {
		return fallback, fallbackKey
	}
	return nil, ""
}

func executeExternalCommand(binary string, args []string, rawCmd string, timeoutMs int64, onStart func(*activeCmd)) (int, string) {
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeoutMs <= 0 {
		timeout = defaultAPICmdTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, binary, args...)
	c.Env = os.Environ()
	if onStart != nil {
		onStart(&activeCmd{cancel: cancel, cmd: c, rawCmd: rawCmd})
	}
	out, err := c.CombinedOutput()
	output := string(out)
	if ctx.Err() == context.DeadlineExceeded {
		return 1, formatCommandTimeoutOutput(output)
	}
	if ctx.Err() == context.Canceled {
		return 1, "命令被终止"
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == -1 {
			return 1, "命令被终止"
		}
		if strings.TrimSpace(output) != "" {
			return 1, output
		}
		return 1, err.Error()
	}
	return 0, output
}

func formatCommandTimeoutOutput(output string) string {
	if strings.TrimSpace(output) == "" {
		return "[Warning: Command execution timed out.]"
	}
	return output + "[Warning: Command execution timed out, the returned content may be incomplete.]"
}

func executeShellCommand(shell, rawCmd string, timeoutMs int64, onStart func(*activeCmd)) (int, string) {
	return executeExternalCommand(shell, []string{"-c", rawCmd}, rawCmd, timeoutMs, onStart)
}

var proxyOsExecutable = os.Executable
var proxySandboxExecutablePathFn = resolveProxySandboxExecutablePath
var proxyPrimeSandboxModeFn = primeProxySandboxMode
var proxyPrimeSandboxDirectoryFn = primeProxySandboxDirectory

func proxyConfigPaths() []string {
	paths := make([]string, 0, 2)
	if executable, err := proxyOsExecutable(); err == nil && strings.TrimSpace(executable) != "" {
		execDir := filepath.Dir(filepath.Clean(executable))
		paths = append(paths, filepath.Join(execDir, "config", "config.json"))
	}
	if cwd, err := os.Getwd(); err == nil {
		cwdPath := filepath.Join(cwd, "config", "config.json")
		if len(paths) == 0 || paths[len(paths)-1] != cwdPath {
			paths = append(paths, cwdPath)
		}
	}
	return paths
}

func proxyStartupConfigPath() string {
	if cwd, err := os.Getwd(); err == nil && strings.TrimSpace(cwd) != "" {
		return filepath.Join(cwd, "config", "config.json")
	}
	executable, err := proxyOsExecutable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Clean(executable)), "config", "config.json")
}

func readProxyStartupConfigRaw() (map[string]interface{}, string, error) {
	for _, path := range proxyConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, path, err
		}
		if raw == nil {
			raw = map[string]interface{}{}
		}
		return raw, path, nil
	}
	path := proxyStartupConfigPath()
	if strings.TrimSpace(path) == "" {
		return nil, "", fmt.Errorf("cannot resolve config/config.json path")
	}
	return nil, path, nil
}

func readProxyStartupConfig() map[string]string {
	raw, _, err := readProxyStartupConfigRaw()
	if err != nil || raw == nil {
		return nil
	}
	out := make(map[string]string, len(raw))
	for key, value := range raw {
		out[key] = strings.TrimSpace(fmt.Sprint(value))
	}
	return out
}

func readProxyChatCleanHours() (int, error) {
	raw, _, err := readProxyStartupConfigRaw()
	if err != nil {
		return 0, fmt.Errorf("read config/config.json.chat: %w", err)
	}
	chatRaw, ok := raw["chat"]
	if !ok {
		return 0, errors.New("config/config.json.chat is required")
	}
	chat, ok := chatRaw.(map[string]interface{})
	if !ok || chat == nil {
		return 0, errors.New("config/config.json.chat must be an object")
	}
	value, ok := chat["clean"].(float64)
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value != math.Trunc(value) || value < 1 || value > float64(math.MaxInt64/int64(time.Hour)) {
		return 0, errors.New("config/config.json.chat.clean must be a positive integer")
	}
	return int(value), nil
}

func configuredProxyStringValue(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	for _, path := range proxyConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		if value := strings.TrimSpace(fmt.Sprint(raw[key])); value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

func validateProxyHost(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("host is required")
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("invalid host: %w", err)
	}
	if !parsed.IsAbs() || parsed.Host == "" || strings.TrimSpace(parsed.Hostname()) == "" {
		return "", fmt.Errorf("host must be absolute http/https URL")
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("host must use http or https")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("host must not include query or fragment")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func configuredProxyHost() string {
	if host, err := validateProxyHost(configuredProxyStringValue("host")); err == nil {
		return host
	}
	return defaultUpstreamHost
}

func configuredProxySandboxApp() string {
	return configuredProxyStringValue("sandbox_app")
}

const defaultInstallAppIntervalMinutes = 60

type proxyInstallAppConfig struct {
	Apps     []string
	Interval int
	Content  string
}

func proxyInstallAppInterval(value interface{}) int {
	interval := defaultInstallAppIntervalMinutes
	switch typed := value.(type) {
	case float64:
		if typed >= 1 && math.Trunc(typed) == typed {
			interval = int(typed)
		}
	case int:
		if typed > 0 {
			interval = typed
		}
	case json.Number:
		if parsed, err := typed.Int64(); err == nil && parsed > 0 {
			interval = int(parsed)
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil && parsed > 0 {
			interval = parsed
		}
	}
	return interval
}

func proxyInstallAppConfigFromValue(raw interface{}, platform string) proxyInstallAppConfig {
	config := proxyInstallAppConfig{
		Apps:     proxyInstallAppsFromConfigValue(raw, platform),
		Interval: defaultInstallAppIntervalMinutes,
		Content:  "请安装 $namelist",
	}
	value, ok := raw.(map[string]interface{})
	if !ok {
		return config
	}
	config.Interval = proxyInstallAppInterval(value["interval"])
	if content := strings.TrimSpace(fmt.Sprint(value["content"])); content != "" && content != "<nil>" {
		config.Content = content
	}
	return config
}

func configuredProxyInstallAppConfig() proxyInstallAppConfig {
	platform := proxyInstallAppPlatformKeyFn()
	for _, path := range proxyConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		value, ok := raw["install_app"]
		if !ok {
			continue
		}
		return proxyInstallAppConfigFromValue(value, platform)
	}
	return proxyInstallAppConfig{
		Interval: defaultInstallAppIntervalMinutes,
		Content:  "请安装 $namelist",
	}
}

func configuredProxyIntValue(key string) (int, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, false
	}
	for _, path := range proxyConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]interface{}
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		value, ok := raw[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			if typed > 0 {
				return int(typed), true
			}
		case int:
			if typed > 0 {
				return typed, true
			}
		case string:
			parsed, err := strconv.Atoi(strings.TrimSpace(typed))
			if err == nil && parsed > 0 {
				return parsed, true
			}
		}
	}
	return 0, false
}

func resolveProxySkillExtractRound() int {
	if value, ok := configuredProxyIntValue("skill_extract"); ok && value > 0 {
		return value
	}
	return 10
}

func configuredProxySkills() []agentcore.Skill {
	for _, path := range proxyConfigPaths() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw struct {
			Skills struct {
				Internal []struct {
					Name  string `json:"name"`
					Alias string `json:"alias"`
				} `json:"internal"`
			} `json:"skills"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		skills := make([]agentcore.Skill, 0, len(raw.Skills.Internal))
		for _, item := range raw.Skills.Internal {
			name := normalizeConfiguredProxySkillName(item.Name)
			if name == "" {
				continue
			}
			skills = append(skills, agentcore.Skill{Name: name, Alias: strings.TrimSpace(item.Alias)})
		}
		return skills
	}
	return nil
}

type proxyMetadataCacheSettings struct {
	PluginInterval time.Duration
	PluginCache    time.Duration
	SkillsInterval time.Duration
	SkillsCache    time.Duration
}

func configuredProxyMetadataCacheSettings() (proxyMetadataCacheSettings, error) {
	settings := proxyMetadataCacheSettings{
		PluginInterval: 120 * time.Second,
		PluginCache:    300 * time.Second,
		SkillsInterval: 120 * time.Second,
		SkillsCache:    300 * time.Second,
	}
	values, _, err := readProxyStartupConfigRaw()
	if err != nil {
		return settings, fmt.Errorf("read config/config.json for metadata cache: %w", err)
	}
	if err := parseProxyMetadataCacheBlock(values, "plugin", &settings.PluginInterval, &settings.PluginCache); err != nil {
		return settings, err
	}
	if err := parseProxyMetadataCacheBlock(values, "skills", &settings.SkillsInterval, &settings.SkillsCache); err != nil {
		return settings, err
	}
	return settings, nil
}

func parseProxyMetadataCacheBlock(values map[string]interface{}, key string, interval, cache *time.Duration) error {
	raw, found := values[key]
	if !found {
		return nil
	}
	block, ok := raw.(map[string]interface{})
	if !ok || block == nil {
		return fmt.Errorf("config/config.json %s must be an object", key)
	}
	parseSeconds := func(field string, target *time.Duration) error {
		value, exists := block[field]
		if !exists {
			return nil
		}
		seconds, ok := proxyPositiveInteger(value)
		if !ok || seconds > int64((1<<63-1)/int64(time.Second)) {
			return fmt.Errorf("config/config.json %s.%s must be a positive integer in seconds", key, field)
		}
		*target = time.Duration(seconds) * time.Second
		return nil
	}
	if err := parseSeconds("interval", interval); err != nil {
		return err
	}
	if err := parseSeconds("cache", cache); err != nil {
		return err
	}
	return nil
}

func proxyPositiveInteger(raw interface{}) (int64, bool) {
	switch value := raw.(type) {
	case int:
		return int64(value), value > 0
	case int64:
		return value, value > 0
	case float64:
		if value <= 0 || value != math.Trunc(value) || value >= float64(int64(^uint64(0)>>1)) {
			return 0, false
		}
		return int64(value), true
	case json.Number:
		parsed, err := value.Int64()
		return parsed, err == nil && parsed > 0
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		return parsed, err == nil && parsed > 0
	default:
		return 0, false
	}
}

func buildProxyRuntimeSkillNames(base []string) []string {
	return buildProxyRuntimeSkillNamesWithConfigured(base, configuredProxySkills())
}

func buildProxyRuntimeSkillNamesWithConfigured(base []string, configured []agentcore.Skill) []string {
	out := make([]string, 0, len(base)+5)
	seen := make(map[string]struct{}, len(base)+4)
	seedreamEnabled := proxySeedreamSkillEnabled()
	appendIfMissing := func(name string, enabled bool) {
		name = strings.TrimSpace(name)
		if !enabled || name == "" {
			return
		}
		if name == seedreamInternalSkillName && !seedreamEnabled {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		out = append(out, name)
		seen[name] = struct{}{}
	}

	for _, name := range base {
		appendIfMissing(name, true)
	}
	for _, skill := range configured {
		appendIfMissing(skill.Name, true)
	}
	appendIfMissing(seedreamInternalSkillName, seedreamEnabled)
	for _, item := range []struct {
		key   string
		skill string
	}{
		{key: "browser", skill: connectsvc.InternalSkillBrowser},
		{key: "email", skill: connectsvc.InternalSkillEmail},
		{key: "feishu", skill: connectsvc.InternalSkillFeishu},
	} {
		status, err := connectsvc.PluginStatusByKey(item.key, nil)
		appendIfMissing(item.skill, err == nil && status != nil && status.Started)
	}
	agentcore.SortSkillNames(out)
	return out
}

func applyProxyConfiguredSkillAliases(options []agentcore.SkillMenuOption, configured []agentcore.Skill) []agentcore.SkillMenuOption {
	aliases := make(map[string]string, len(configured))
	for _, skill := range configured {
		aliases[skill.Name] = skill.Alias
	}
	for index := range options {
		if alias, exists := aliases[options[index].Name]; exists {
			options[index].Alias = alias
		}
	}
	return options
}

func proxySandboxExecutableCandidates(raw, mode string) []string {
	raw = filepath.Clean(raw)
	var candidates []string
	addCandidate := func(path string) {
		path = filepath.Clean(path)
		for _, existing := range candidates {
			if existing == path {
				return
			}
		}
		candidates = append(candidates, path)
	}

	baseDir := raw
	appDir := ""
	switch {
	case strings.HasSuffix(strings.ToLower(raw), filepath.Clean("/Contents/MacOS/CLI_SANDBOX")):
		appDir = filepath.Dir(filepath.Dir(filepath.Dir(raw)))
		baseDir = filepath.Dir(appDir)
	case strings.HasSuffix(strings.ToLower(raw), ".app"):
		appDir = raw
		baseDir = filepath.Dir(appDir)
	}
	if appDir != "" {
		addCandidate(filepath.Join(baseDir, mode, "CLI_SANDBOX.app", "Contents", "MacOS", "CLI_SANDBOX"))
		addCandidate(filepath.Join(appDir, "Contents", "MacOS", "CLI_SANDBOX"))
		return candidates
	}

	addCandidate(filepath.Join(raw, mode, "CLI_SANDBOX.app", "Contents", "MacOS", "CLI_SANDBOX"))
	addCandidate(filepath.Join(raw, mode, "CLI_SANDBOX"))
	addCandidate(filepath.Join(raw, "helpers", mode, "CLI_SANDBOX"))
	addCandidate(raw)
	return candidates
}

func resolveProxySandboxExecutablePath(mode string) (string, error) {
	mode = sandboxstate.NormalizeMode(mode)
	if mode == "" {
		return "", fmt.Errorf("sandbox mode is required")
	}
	raw := strings.TrimSpace(configuredProxySandboxApp())
	if raw == "" {
		return "", fmt.Errorf("sandbox_app is not configured")
	}
	executable, err := proxyOsExecutable()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	baseDir := filepath.Dir(filepath.Clean(executable))
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(baseDir, raw)
	}
	raw = filepath.Clean(raw)
	for _, candidate := range proxySandboxExecutableCandidates(raw, mode) {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("sandbox helper stat failed for mode=%s: %w", mode, err)
		}
	}
	return "", fmt.Errorf("sandbox helper not found for mode=%s", mode)
}

func sandboxModeRequiresDirectoryPick(mode string) bool {
	switch sandboxstate.NormalizeMode(mode) {
	case sandboxstate.ModeFilePick, sandboxstate.ModeFilePickNet:
		return true
	default:
		return false
	}
}

func primeProxySandboxMode(mode string) (string, error) {
	mode = sandboxstate.NormalizeMode(mode)
	if !sandboxModeRequiresDirectoryPick(mode) {
		return "", nil
	}
	helperPath, err := proxySandboxExecutablePathFn(mode)
	if err != nil {
		return "", err
	}
	log.Printf("sandbox prime start mode=%s helper=%s", mode, helperPath)
	cmd := exec.Command(helperPath)
	cmd.Env = append(os.Environ(), "CLI_SANDBOX_FORCE_PICK=1")
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text != "" {
			log.Printf("sandbox prime failed mode=%s helper=%s err=%v output=%q", mode, helperPath, err, text)
			return "", errors.New(text)
		}
		log.Printf("sandbox prime failed mode=%s helper=%s err=%v", mode, helperPath, err)
		return "", err
	}
	log.Printf("sandbox prime done mode=%s helper=%s", mode, helperPath)
	return text, nil
}

func primeProxySandboxDirectory(mode, dir string) (string, error) {
	mode = sandboxstate.NormalizeMode(mode)
	dir = strings.TrimSpace(dir)
	if !sandboxModeRequiresDirectoryPick(mode) {
		if dir == "" {
			return "", nil
		}
		if mode == "" {
			return "", fmt.Errorf("sandbox off does not support manual directory whitelist")
		}
		return "", fmt.Errorf("sandbox mode %s does not support manual directory whitelist", mode)
	}
	if dir == "" {
		return proxyPrimeSandboxModeFn(mode)
	}
	helperPath, err := proxySandboxExecutablePathFn(mode)
	if err != nil {
		return "", err
	}
	log.Printf("sandbox prime set-dir start mode=%s helper=%s dir=%s", mode, helperPath, dir)
	cmd := exec.Command(helperPath, "--allowed-dir", dir)
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text != "" {
			log.Printf("sandbox prime set-dir failed mode=%s helper=%s dir=%s err=%v output=%q", mode, helperPath, dir, err, text)
			return "", errors.New(text)
		}
		log.Printf("sandbox prime set-dir failed mode=%s helper=%s dir=%s err=%v", mode, helperPath, dir, err)
		return "", err
	}
	log.Printf("sandbox prime set-dir done mode=%s helper=%s dir=%s", mode, helperPath, text)
	if text == "" {
		text = dir
	}
	return text, nil
}

func executeSandboxCommandWithPath(path, shell, rawCmd string, timeoutMs int64, allowedDir string, onStart func(*activeCmd)) (int, string) {
	args := []string{"--cmd", rawCmd}
	if allowedDir = strings.TrimSpace(allowedDir); allowedDir != "" {
		args = append(args, "--allowed-dir", allowedDir)
	}
	if shell = strings.TrimSpace(shell); shell != "" {
		args = append(args, "--shell", shell)
	}
	if timeoutMs > 0 {
		args = append(args, "--timeout", strconv.FormatInt(timeoutMs, 10))
	}
	return executeExternalCommand(path, args, rawCmd, timeoutMs, onStart)
}

func executeSandboxCommandLogged(scope, agentID, chatID, tid, mode, allowedDir, shell, rawCmd string, timeoutMs int64, onStart func(*activeCmd)) (int, string) {
	path, err := proxySandboxExecutablePathFn(mode)
	if err != nil {
		log.Printf("%s: sandbox exec prepare failed agentId=%s chatId=%s tid=%s err=%v cmd=%q",
			scope,
			strings.TrimSpace(agentID),
			strings.TrimSpace(chatID),
			strings.TrimSpace(tid),
			err,
			rawCmd,
		)
		return 1, err.Error()
	}
	log.Printf("%s: sandbox exec start agentId=%s chatId=%s tid=%s helper=%s shell=%s timeoutMs=%d mode=%s cmd=%q",
		scope,
		strings.TrimSpace(agentID),
		strings.TrimSpace(chatID),
		strings.TrimSpace(tid),
		strings.TrimSpace(path),
		strings.TrimSpace(shell),
		timeoutMs,
		mode,
		rawCmd,
	)
	startedAt := time.Now()
	status, output := executeSandboxCommandWithPath(path, shell, rawCmd, timeoutMs, allowedDir, onStart)
	log.Printf("%s: sandbox exec done agentId=%s chatId=%s tid=%s status=%d durationMs=%d mode=%s output=%q",
		scope,
		strings.TrimSpace(agentID),
		strings.TrimSpace(chatID),
		strings.TrimSpace(tid),
		status,
		time.Since(startedAt).Milliseconds(),
		mode,
		output,
	)
	return status, output
}

func sandboxStateForSession(chatID string) (sandboxstate.State, bool, error) {
	db, err := getDataDB()
	if err != nil {
		return sandboxstate.State{}, false, err
	}
	state, recorded, err := sandboxstate.Get(db, "", chatID)
	if err != nil {
		return sandboxstate.State{}, false, err
	}
	if !recorded {
		return sandboxstate.State{}, false, nil
	}
	return state, true, nil
}

func sandboxModeForSession(chatID string) (string, error) {
	state, recorded, err := sandboxStateForSession(chatID)
	if err != nil {
		return "", err
	}
	if !recorded {
		return "", nil
	}
	return sandboxstate.NormalizeMode(state.Sandbox), nil
}

func sandboxModeForLog(value string) string {
	mode := sandboxstate.NormalizeMode(value)
	if mode == "" {
		return "off"
	}
	return mode
}

func logProxySandboxChange(agentID, chatID, fromMode, toMode string) {
	log.Printf("sandbox change agentId=%s chatId=%s from=%s to=%s",
		strings.TrimSpace(agentID),
		strings.TrimSpace(chatID),
		sandboxModeForLog(fromMode),
		sandboxModeForLog(toMode),
	)
}

// HandleCmd serves POST /api/cmd, executing a command for an agent chat from localhost only.
func (p *ProxyServer) HandleCmd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !sharedutil.IsLocalExecutionRequest(r) {
		sharedutil.WriteCmdResponse(w, http.StatusForbidden, CmdResponse{Status: 1, Content: "only localhost requests can execute commands"})
		return
	}

	var req CmdRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sharedutil.WriteCmdResponse(w, http.StatusBadRequest, CmdResponse{Status: 1, Content: "invalid JSON body"})
		return
	}
	sharedutil.NormalizeCmdRequest(&req)
	if req.AgentID == "" {
		sharedutil.WriteCmdResponse(w, http.StatusBadRequest, CmdResponse{Status: 1, Content: "agentId is required"})
		return
	}
	if req.ChatID == "" {
		sharedutil.WriteCmdResponse(w, http.StatusBadRequest, CmdResponse{Status: 1, AgentID: req.AgentID, Content: "chatId is required"})
		return
	}
	if req.Cmd == "" {
		sharedutil.WriteCmdResponse(w, http.StatusBadRequest, CmdResponse{Status: 1, AgentID: req.AgentID, ChatID: req.ChatID, Content: "cmd is required"})
		return
	}
	if sharedutil.ContainsBlockedCommand(req.Cmd) {
		sharedutil.WriteCmdResponse(w, http.StatusBadRequest, CmdResponse{
			Status:  1,
			AgentID: req.AgentID,
			ChatID:  req.ChatID,
			Cmd:     req.Cmd,
			Content: "command contains blocked token rm",
		})
		return
	}

	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		log.Printf("api/cmd: agent scan error: %v", err)
		sharedutil.WriteCmdResponse(w, http.StatusInternalServerError, CmdResponse{
			Status:  1,
			AgentID: req.AgentID,
			ChatID:  req.ChatID,
			Content: "failed to get agent metadata",
		})
		return
	}
	agent := findAgent(metadata.Agents, req.AgentID)
	if agent == nil {
		sharedutil.WriteCmdResponse(w, http.StatusNotFound, CmdResponse{
			Status:  1,
			AgentID: req.AgentID,
			ChatID:  req.ChatID,
			Content: "agent not found or deleted",
		})
		return
	}

	tid := req.Tid
	if tid == "" {
		tid = sharedutil.GenerateCmdTID()
	}
	receivedAt := time.Now().Format("2006-01-02T15:04:05.000")
	cmdLogID, err := insertCmdLog(req.AgentID, req.ChatID, tid, req.Cmd, receivedAt)
	if err != nil {
		log.Printf("api/cmd: insert cmd_log failed: %v", err)
	}

	sandboxState, recorded, err := sandboxStateForSession(req.ChatID)
	if err != nil {
		log.Printf("api/cmd: sandbox lookup failed: agentId=%s chatId=%s err=%v", req.AgentID, req.ChatID, err)
		sharedutil.WriteCmdResponse(w, http.StatusInternalServerError, CmdResponse{
			Status:  1,
			AgentID: req.AgentID,
			ChatID:  req.ChatID,
			Tid:     tid,
			Cmd:     req.Cmd,
			Content: "failed to query sandbox state",
		})
		return
	}
	sandboxMode := ""
	sandboxAllowedDir := ""
	if recorded {
		sandboxMode = sandboxstate.NormalizeMode(sandboxState.Sandbox)
		sandboxAllowedDir = sandboxState.AllowedDir
	}

	var activeKey string
	var status int
	var output string
	if sandboxMode != "" {
		status, output = executeSandboxCommandLogged("api/cmd", req.AgentID, req.ChatID, tid, sandboxMode, sandboxAllowedDir, sharedutil.DefaultExecShell(), req.Cmd, req.Timeout, func(ac *activeCmd) {
			ac.agentID = req.AgentID
			ac.chatID = req.ChatID
			ac.tid = tid
			ac.startedAt = receivedAt
			activeKey = registerActiveCmd(ac)
		})
	} else {
		status, output = executeShellCommand(sharedutil.DefaultExecShell(), req.Cmd, req.Timeout, func(ac *activeCmd) {
			ac.agentID = req.AgentID
			ac.chatID = req.ChatID
			ac.tid = tid
			ac.startedAt = receivedAt
			activeKey = registerActiveCmd(ac)
		})
	}
	if activeKey != "" {
		unregisterActiveCmd(activeKey)
	}
	completedAt := time.Now().Format("2006-01-02T15:04:05.000")
	if err := updateCmdLog(cmdLogID, output, status, completedAt); err != nil {
		log.Printf("api/cmd: update cmd_log failed: %v", err)
	}

	sharedutil.WriteCmdResponse(w, http.StatusOK, CmdResponse{
		Status:      status,
		AgentID:     req.AgentID,
		ChatID:      req.ChatID,
		Tid:         tid,
		Cmd:         req.Cmd,
		Output:      output,
		ReceivedAt:  receivedAt,
		CompletedAt: completedAt,
	})
}

// HandleKill serves POST /api/kill, terminating an active command for an agent chat from localhost only.
func (p *ProxyServer) HandleKill(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !sharedutil.IsLocalExecutionRequest(r) {
		sharedutil.WriteKillResponse(w, http.StatusForbidden, KillResponse{Status: 1, Content: "only localhost requests can execute commands"})
		return
	}

	var req KillRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sharedutil.WriteKillResponse(w, http.StatusBadRequest, KillResponse{Status: 1, Content: "invalid JSON body"})
		return
	}
	sharedutil.NormalizeKillRequest(&req)
	if req.AgentID == "" {
		sharedutil.WriteKillResponse(w, http.StatusBadRequest, KillResponse{Status: 1, Content: "agentId is required"})
		return
	}
	if req.ChatID == "" {
		sharedutil.WriteKillResponse(w, http.StatusBadRequest, KillResponse{Status: 1, AgentID: req.AgentID, Content: "chatId is required"})
		return
	}
	if req.Cmd == "" {
		sharedutil.WriteKillResponse(w, http.StatusBadRequest, KillResponse{Status: 1, AgentID: req.AgentID, ChatID: req.ChatID, Content: "cmd is required"})
		return
	}

	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		log.Printf("api/kill: agent scan error: %v", err)
		sharedutil.WriteKillResponse(w, http.StatusInternalServerError, KillResponse{
			Status:  1,
			AgentID: req.AgentID,
			ChatID:  req.ChatID,
			Content: "failed to get agent metadata",
		})
		return
	}
	agent := findAgent(metadata.Agents, req.AgentID)
	if agent == nil {
		sharedutil.WriteKillResponse(w, http.StatusNotFound, KillResponse{
			Status:  1,
			AgentID: req.AgentID,
			ChatID:  req.ChatID,
			Content: "agent not found or deleted",
		})
		return
	}

	receivedAt := time.Now().Format("2006-01-02T15:04:05.000")
	logID, err := insertKillLog(req.AgentID, req.ChatID, req.Tid, req.Cmd, receivedAt)
	if err != nil {
		log.Printf("api/kill: insert kill_log failed: %v", err)
	}

	ac, key := findActiveCmd(req.AgentID, req.ChatID, req.Tid, req.Cmd)
	if ac == nil {
		completedAt := time.Now().Format("2006-01-02T15:04:05.000")
		_ = updateKillLog(logID, completedAt)
		sharedutil.WriteKillResponse(w, http.StatusNotFound, KillResponse{
			Status:      1,
			AgentID:     req.AgentID,
			ChatID:      req.ChatID,
			Tid:         req.Tid,
			Cmd:         req.Cmd,
			Content:     "active command not found",
			ReceivedAt:  receivedAt,
			CompletedAt: completedAt,
		})
		return
	}

	if ac.cancel != nil {
		ac.cancel()
	}
	if ac.cmd != nil && ac.cmd.Process != nil {
		if runtime.GOOS == "windows" {
			_ = ac.cmd.Process.Kill()
		} else {
			_ = ac.cmd.Process.Signal(syscall.SIGKILL)
		}
	}
	unregisterActiveCmd(key)

	completedAt := time.Now().Format("2006-01-02T15:04:05.000")
	if err := updateKillLog(logID, completedAt); err != nil {
		log.Printf("api/kill: update kill_log failed: %v", err)
	}

	sharedutil.WriteKillResponse(w, http.StatusOK, KillResponse{
		Status:      0,
		AgentID:     req.AgentID,
		ChatID:      req.ChatID,
		Tid:         ac.tid,
		Cmd:         ac.rawCmd,
		Content:     "killed",
		ReceivedAt:  receivedAt,
		CompletedAt: completedAt,
	})
}

// HandleAgentIDs serves GET /api/agentId, returning all agent IDs as a JSON array.
func (p *ProxyServer) HandleAgentIDs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ids, err := agentcore.ListAgentIDs(p.AgentDir)
	if err != nil {
		log.Printf("agent directory read error: %v", err)
		http.Error(w, "Failed to list agent IDs", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ids)
}

func swarmAgentIDs(metadata *AgentOutput, excludeAgentID string) []string {
	if metadata == nil || len(metadata.Agents) == 0 {
		return []string{}
	}
	exclude := strings.TrimSpace(excludeAgentID)
	ids := make([]string, 0, len(metadata.Agents))
	for _, agent := range metadata.Agents {
		if agent.RouterDisable {
			continue
		}
		if exclude != "" && strings.TrimSpace(agent.AgentID) == exclude {
			continue
		}
		ids = append(ids, agent.AgentID)
	}
	return ids
}

// HandleSwarmAgents serves GET /api/swarm_agent, returning all Agent IDs with SWARM enabled.
func (p *ProxyServer) HandleSwarmAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		log.Printf("swarm agent metadata error: %v", err)
		http.Error(w, "Failed to get agent metadata", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(swarmAgentIDs(metadata, r.URL.Query().Get("agentId")))
}

// HandleDeviceID returns or updates the active deviceId used by the proxy.
func (p *ProxyServer) HandleDeviceID(w http.ResponseWriter, r *http.Request) {
	writeJSON := func(code int, payload map[string]interface{}) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(payload)
	}
	switch r.Method {
	case http.MethodGet:
		deviceID := p.currentDeviceID()
		if deviceID == "" {
			writeJSON(http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "deviceId is empty"})
			return
		}
		writeJSON(http.StatusOK, map[string]interface{}{"status": 0, "deviceId": deviceID})
	case http.MethodPost:
		if !isProxyLocalManagementRequest(r) {
			writeJSON(http.StatusForbidden, map[string]interface{}{"status": 1, "content": "only localhost requests can modify deviceId"})
			return
		}
		defer r.Body.Close()
		var request struct {
			DeviceID string `json:"deviceId"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			writeJSON(http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "invalid deviceId request: " + err.Error()})
			return
		}
		deviceID := strings.TrimSpace(request.DeviceID)
		if deviceID == "" {
			writeJSON(http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "deviceId cannot be empty"})
			return
		}
		if err := writeProxyPersistentDeviceID(deviceID); err != nil {
			writeJSON(http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "save deviceId failed: " + err.Error()})
			return
		}
		p.setSavedDeviceID(deviceID)
		writeJSON(http.StatusOK, map[string]interface{}{"status": 0, "deviceId": deviceID})
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandlePluginsMeta serves GET /api/plugins/meta, returning available plugin metadata.
func (p *ProxyServer) HandlePluginsMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	items, err := p.getPluginMetadata()
	if err != nil {
		log.Printf("plugins meta error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]any{
			"status":  1,
			"content": err.Error(),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status": 0,
		"data":   items,
	})
}

// HandlePluginsLog serves GET /api/plugins/log?key=xxx, streaming plugin logs via SSE.
func (p *ProxyServer) HandlePluginsLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	plugin := strings.TrimSpace(r.URL.Query().Get("key"))
	if plugin == "" {
		http.Error(w, "key is required", http.StatusBadRequest)
		return
	}

	logPath, err := pluginlog.ResolveLogPath(plugin)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	lastLines := pluginlog.DefaultLastLines
	if raw := strings.TrimSpace(r.URL.Query().Get("last")); raw != "" {
		value, convErr := strconv.Atoi(raw)
		if convErr != nil || value < 0 {
			http.Error(w, "last must be a non-negative integer", http.StatusBadRequest)
			return
		}
		lastLines = value
	}

	if err := pluginlog.ServeSSE(r.Context(), w, logPath, pluginlog.Options{LastLines: lastLines}); err != nil && r.Context().Err() == nil {
		log.Printf("plugins log stream ended: plugin=%s log=%s err=%v", plugin, logPath, err)
	}
}

// HandlePluginsStatus serves GET /api/plugins/status?key=xxx, returning plugin running state.
func (p *ProxyServer) HandlePluginsStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name, flags, err := parsePluginActionRequest(r)
	if err != nil {
		connectsvc.WritePluginActionError(w, http.StatusBadRequest, err)
		return
	}

	result, err := connectsvc.PluginStatusByKey(name, flags)
	if err != nil {
		log.Printf("plugins status error: %v", err)
		connectsvc.WritePluginActionError(w, connectsvc.PluginActionStatusCode(err), err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status": 0,
		"data":   buildPluginStatusResponse(result),
	})
}

// HandlePluginsConfig serves POST /api/plugins/config, creating or updating plugin config.
func (p *ProxyServer) HandlePluginsConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	input, err := parsePluginConfigRequest(r)
	if err != nil {
		writePluginConfigError(w, http.StatusBadRequest, err)
		return
	}
	input.Name = firstNonEmpty(input.Key, input.Name)

	svc, release, err := p.borrowConnectService()
	if err != nil {
		log.Printf("plugins config error: %v", err)
		writePluginConfigError(w, http.StatusBadRequest, err)
		return
	}
	defer release()

	item, err := connectsvc.UpsertPluginConfigWithService(svc, input)
	if err != nil {
		log.Printf("plugins config error: %v", err)
		writePluginConfigError(w, http.StatusBadRequest, err)
		return
	}
	if err := p.refreshPluginMetadataNow(); err != nil {
		log.Printf("WARN plugins config saved but metadata refresh failed: %v", err)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status": 0,
		"data":   item,
	})
}

func (p *ProxyServer) HandlePluginsStart(w http.ResponseWriter, r *http.Request) {
	p.handlePluginAction(w, r, "start")
}

func (p *ProxyServer) HandlePluginsStop(w http.ResponseWriter, r *http.Request) {
	p.handlePluginAction(w, r, "stop")
}

func (p *ProxyServer) HandlePluginsExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name, command, flags, err := connectsvc.ParsePluginExecRequest(r)
	if err != nil {
		connectsvc.WritePluginActionError(w, http.StatusBadRequest, err)
		return
	}
	ensurePluginConnectBin(flags)

	result, err := connectsvc.RunPluginExecCommand(name, command, flags, p.PluginExecTimeout)
	if err != nil {
		log.Printf("plugins exec error: %v", err)
		connectsvc.WritePluginActionError(w, connectsvc.PluginActionStatusCode(err), err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status": 0,
		"data":   buildPluginActionResponse(result),
	})
}

func (p *ProxyServer) handlePluginAction(w http.ResponseWriter, r *http.Request, action string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name, flags, err := parsePluginActionRequest(r)
	if err != nil {
		connectsvc.WritePluginActionError(w, http.StatusBadRequest, err)
		return
	}
	ensurePluginConnectBin(flags)

	result, err := connectsvc.RunPluginAction(name, action, flags)
	if err != nil {
		log.Printf("plugins %s error: %v", action, err)
		connectsvc.WritePluginActionError(w, connectsvc.PluginActionStatusCode(err), err)
		return
	}
	if err := p.refreshPluginMetadataNow(); err != nil {
		log.Printf("WARN plugins %s succeeded but metadata refresh failed plugin=%s: %v", action, name, err)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status": 0,
		"data":   buildPluginActionResponse(result),
	})
}

func ensurePluginConnectBin(flags map[string]string) {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	connectsvc.EnsureConnectBinary(flags, exe)
}

func resolveProxyPluginExecTimeout() time.Duration {
	if value, ok := configuredProxyIntValue("plugin_exec_timeout"); ok && value > 0 {
		return time.Duration(value) * time.Millisecond
	}
	return time.Duration(defaultPluginExecTimeoutMs) * time.Millisecond
}

// HandleFolder serves GET /api/folder?agentId=xxx, opens the agent's workspace folder.
func (p *ProxyServer) HandleFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	pathParam := normalizeQuotedPathArg(r.URL.Query().Get("path"))
	if pathParam != "" {
		expandedPath, err := ExpandPath(pathParam)
		if err != nil {
			http.Error(w, "Failed to expand path: "+err.Error(), http.StatusBadRequest)
			return
		}
		if !filepath.IsAbs(expandedPath) {
			http.Error(w, "path must be absolute", http.StatusBadRequest)
			return
		}
		resolved, err := ResolveCaseInsensitive(expandedPath)
		if err != nil {
			http.Error(w, "Failed to resolve path: "+err.Error(), http.StatusNotFound)
			return
		}
		info, err := os.Stat(resolved)
		if err != nil {
			http.Error(w, "Failed to access path: "+err.Error(), http.StatusNotFound)
			return
		}
		if !info.IsDir() {
			http.Error(w, "path is not a directory", http.StatusBadRequest)
			return
		}
		if err := OpenFolder(resolved); err != nil {
			log.Printf("open folder error: %v", err)
			http.Error(w, "Failed to open folder: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "path": resolved})
		return
	}

	agentID := r.URL.Query().Get("agentId")
	if agentID == "" {
		http.Error(w, "agentId is required", http.StatusBadRequest)
		return
	}

	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		log.Printf("agent scan error: %v", err)
		http.Error(w, "Failed to get agent metadata", http.StatusInternalServerError)
		return
	}

	var workspace string
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			workspace = a.Workspace
			break
		}
	}
	if workspace == "" {
		http.Error(w, "Agent not found: "+agentID, http.StatusNotFound)
		return
	}

	// Optional dir parameter to open a subdirectory
	dir := normalizeQuotedPathArg(r.URL.Query().Get("dir"))
	target := workspace
	if dir != "" {
		target = filepath.Join(workspace, dir)
	}

	if err := OpenFolder(target); err != nil {
		log.Printf("open folder error: %v", err)
		http.Error(w, "Failed to open folder: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "path": target})
}

// OpenFolder opens a folder using the system's file manager.
var openFolderFn = openFolderSystem
var openFolderSystemGOOS = runtime.GOOS
var openFolderSystemIsWSLFn = proxyInstallAppIsWSL
var openFolderSystemExecCommandFn = exec.Command
var openFolderSystemForegroundWSLFn = openFolderSystemForegroundWSL
var openFolderSystemStartCommandFn = func(name string, args ...string) error {
	return openFolderSystemExecCommandFn(name, args...).Start()
}
var openFolderSystemRunCommandFn = func(name string, args ...string) error {
	return openFolderSystemExecCommandFn(name, args...).Run()
}
var openFolderSystemLookPathFn = exec.LookPath
var openFolderSystemStatFn = os.Stat
var openFolderSystemOutputFn = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

func OpenFolder(path string) error {
	return openFolderFn(path)
}

func openFolderSystem(path string) error {
	if openFolderSystemGOOS == "linux" && openFolderSystemIsWSLFn() {
		if err := openFolderSystemRunCommandFn("xdg-open", path); err == nil {
			return nil
		}
		if err := openFolderSystemForegroundWSLFn(path); err == nil {
			return nil
		}
	}
	cmd, args, err := openFolderSystemCommand(path)
	if err != nil {
		return err
	}
	return openFolderSystemStartCommandFn(cmd, args...)
}

func openFolderSystemCommand(path string) (string, []string, error) {
	switch openFolderSystemGOOS {
	case "darwin":
		return "open", []string{path}, nil
	case "linux":
		if openFolderSystemIsWSLFn() {
			return openFolderSystemCommandWSL(path)
		}
		return "xdg-open", []string{path}, nil
	case "windows":
		return "explorer", []string{path}, nil
	default:
		return "", nil, fmt.Errorf("unsupported OS: %s", openFolderSystemGOOS)
	}
}

func openFolderSystemCommandWSL(path string) (string, []string, error) {
	winPath, err := openFolderSystemWSLPath(path)
	if err != nil {
		return "", nil, err
	}
	if exePath, ok := openFolderSystemFirstExistingFile("/mnt/c/Windows/explorer.exe"); ok {
		return exePath, []string{winPath}, nil
	}
	if exePath, ok := openFolderSystemFirstLookPath("explorer.exe"); ok {
		return exePath, []string{winPath}, nil
	}
	if exePath, ok := openFolderSystemFirstExistingFile("/mnt/c/Windows/System32/cmd.exe"); ok {
		return exePath, []string{"/c", "start", "", winPath}, nil
	}
	if exePath, ok := openFolderSystemFirstLookPath("cmd.exe"); ok {
		return exePath, []string{"/c", "start", "", winPath}, nil
	}
	return "", nil, errors.New("WSL open folder requires explorer.exe or cmd.exe")
}

func openFolderSystemWSLPath(path string) (string, error) {
	out, err := openFolderSystemOutputFn("wslpath", "-w", path)
	if err != nil {
		return "", fmt.Errorf("convert WSL path: %w", err)
	}
	winPath := strings.TrimSpace(string(out))
	if winPath == "" {
		return "", errors.New("convert WSL path: empty result")
	}
	return winPath, nil
}

func openFolderSystemForegroundWSL(path string) error {
	winPath, err := openFolderSystemWSLPath(path)
	if err != nil {
		return err
	}
	executable, ok := openFolderSystemPowerShellExecutable()
	if !ok {
		return errors.New("WSL foreground open requires PowerShell")
	}
	return openFolderSystemRunCommandFn(executable, openFolderSystemPowerShellArgs(winPath)...)
}

func openFolderSystemPowerShellExecutable() (string, bool) {
	if path, ok := openFolderSystemFirstExistingFile(
		"/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe",
		"/mnt/c/Program Files/PowerShell/7/pwsh.exe",
	); ok {
		return path, true
	}
	if path, ok := openFolderSystemFirstLookPath("powershell.exe", "pwsh.exe", "powershell", "pwsh"); ok {
		return path, true
	}
	return "", false
}

func openFolderSystemPowerShellArgs(winPath string) []string {
	return []string{
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle",
		"Hidden",
		"-ExecutionPolicy",
		"Bypass",
		"-EncodedCommand",
		openFolderSystemEncodePowerShellCommand(openFolderSystemBuildForegroundScript(winPath)),
	}
}

func openFolderSystemBuildForegroundScript(winPath string) string {
	escapedPath := strings.ReplaceAll(winPath, "'", "''")
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms | Out-Null
Add-Type @"
using System;
using System.Runtime.InteropServices;
public static class DeepRightWin32 {
  [DllImport("user32.dll")]
  public static extern bool ShowWindowAsync(IntPtr hWnd, int nCmdShow);
  [DllImport("user32.dll")]
  public static extern bool SetForegroundWindow(IntPtr hWnd);
}
"@ | Out-Null
$path = '%s'
$normalizedPath = [System.IO.Path]::GetFullPath($path)
$shell = New-Object -ComObject Shell.Application
$ws = New-Object -ComObject WScript.Shell
Start-Process explorer.exe -ArgumentList $path | Out-Null
$windowRef = $null
for ($i = 0; $i -lt 40 -and -not $windowRef; $i++) {
  Start-Sleep -Milliseconds 250
  foreach ($window in @($shell.Windows())) {
    try {
      $folderPath = $window.Document.Folder.Self.Path
      if ([string]::IsNullOrWhiteSpace($folderPath)) { continue }
      $candidatePath = [System.IO.Path]::GetFullPath($folderPath)
      if ([string]::Equals($candidatePath, $normalizedPath, [System.StringComparison]::OrdinalIgnoreCase)) {
        $windowRef = $window
        break
      }
    } catch {}
  }
}
if (-not $windowRef) { exit 7 }
$hwnd = [IntPtr]::new([int64]$windowRef.HWND)
if ($hwnd -eq [IntPtr]::Zero) { exit 8 }
[System.Windows.Forms.SendKeys]::SendWait('%%')
Start-Sleep -Milliseconds 100
[DeepRightWin32]::ShowWindowAsync($hwnd, 9) | Out-Null
Start-Sleep -Milliseconds 100
$activated = $false
for ($i = 0; $i -lt 10 -and -not $activated; $i++) {
  try { $null = $ws.AppActivate($windowRef.LocationName) } catch {}
  $activated = [DeepRightWin32]::SetForegroundWindow($hwnd)
  if (-not $activated) {
    Start-Sleep -Milliseconds 150
  }
}
if (-not $activated) { exit 9 }
`, escapedPath)
}

func openFolderSystemEncodePowerShellCommand(script string) string {
	runes := utf16.Encode([]rune(script))
	encoded := make([]byte, 0, len(runes)*2)
	for _, r := range runes {
		encoded = append(encoded, byte(r), byte(r>>8))
	}
	return base64.StdEncoding.EncodeToString(encoded)
}

func openFolderSystemFirstExistingFile(paths ...string) (string, bool) {
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		info, err := openFolderSystemStatFn(path)
		if err == nil && info != nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
}

func openFolderSystemFirstLookPath(names ...string) (string, bool) {
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		path, err := openFolderSystemLookPathFn(name)
		if err == nil && strings.TrimSpace(path) != "" {
			return path, true
		}
	}
	return "", false
}

func proxyBrowserURL(port int) string {
	if port <= 0 {
		port = 8080
	}
	return fmt.Sprintf("http://localhost:%d/site/#app", port)
}

// HandleSkills serves GET /api/skills?agentId=xxx, returning skill names for the agent.
func (p *ProxyServer) HandleSkills(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agentID := r.URL.Query().Get("agentId")
	if agentID == "" {
		http.Error(w, "agentId is required", http.StatusBadRequest)
		return
	}

	chatID := strings.TrimSpace(r.URL.Query().Get("chatId"))
	var (
		metadata *AgentOutput
		err      error
	)
	if chatID != "" {
		metadata, err = getAgentOutputForChat(p.AgentDir, p.currentDeviceID(), p.CacheTTL, chatID)
	} else {
		metadata, err = getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	}
	if err != nil {
		log.Printf("agent scan error: %v", err)
		http.Error(w, "Failed to get agent metadata", http.StatusInternalServerError)
		return
	}

	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			configured := configuredProxySkills()
			baseNames := agentcore.SkillNames(a.Skills)
			names := buildProxyRuntimeSkillNamesWithConfigured(baseNames, configured)
			if r.URL.Query().Get("includeAlias") == "1" {
				w.Header().Set("Content-Type", "application/json")
				options := agentcore.SkillMenuOptions(a.Skills, names)
				_ = json.NewEncoder(w).Encode(applyProxyConfiguredSkillAliases(options, configured))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(names)
			return
		}
	}
	http.Error(w, "Agent not found: "+agentID, http.StatusNotFound)
}

func resolveSkillsWarningRoot(p *ProxyServer) string {
	if p != nil && strings.TrimSpace(p.WarningScanRoot) != "" {
		return strings.TrimSpace(p.WarningScanRoot)
	}
	if p != nil && strings.TrimSpace(p.AgentDir) != "" {
		return filepath.Join(strings.TrimSpace(p.AgentDir), "skills")
	}
	return "skills"
}

func syncSkillsWarnings(p *ProxyServer) error {
	root := resolveSkillsWarningRoot(p)
	dbPath, err := getDataDBPath()
	if err != nil {
		return err
	}
	_, err = skillscore.ScanAndSyncWarnings(root, dbPath)
	return err
}

// HandleSkillsWarning serves GET /skills_warning, returning current SKILL parse warnings.
func (p *ProxyServer) HandleSkillsWarning(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if refresh := strings.TrimSpace(r.URL.Query().Get("refresh")); refresh != "" && refresh != "0" && strings.ToLower(refresh) != "false" {
		if err := syncSkillsWarnings(p); err != nil {
			log.Printf("skills warning refresh error: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
			return
		}
	}

	dbPath, err := getDataDBPath()
	if err != nil {
		http.Error(w, "Failed to resolve data path", http.StatusInternalServerError)
		return
	}
	store, err := skillscore.OpenWarningStore(dbPath)
	if err != nil {
		log.Printf("skills warning open db error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	items, err := store.List()
	if err != nil {
		log.Printf("skills warning list error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"status": 0, "data": items})
}

// FileEntry represents a file or directory in a listing.
type FileEntry struct {
	Name                   string `json:"name"`
	Type                   string `json:"type"`
	HasSkill               bool   `json:"hasSkill,omitempty"`
	SkillDisabled          bool   `json:"skillDisabled,omitempty"`
	SkillDisabledSelf      bool   `json:"skillDisabledSelf,omitempty"`
	SkillDisabledInherited bool   `json:"skillDisabledInherited,omitempty"`
}

type knowledgeTreeNode struct {
	Name     string
	Children []*knowledgeTreeNode
}

func normalizeQuotedPathArg(path string) string {
	trimmed := strings.TrimSpace(path)
	if len(trimmed) >= 2 {
		if (trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') || (trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'') {
			return strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		}
	}
	return trimmed
}

// ExpandPath expands ~ to the user's home directory.
func ExpandPath(path string) (string, error) {
	path = normalizeQuotedPathArg(path)
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}
	return path, nil
}

// HandleFiles serves GET /api/files?path=xxx, listing files and dirs with prefix matching.
func (p *ProxyServer) HandleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	dirPath := r.URL.Query().Get("path")
	if dirPath == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}

	expanded, err := ExpandPath(dirPath)
	if err != nil {
		http.Error(w, "Failed to expand path: "+err.Error(), http.StatusBadRequest)
		return
	}

	// If path is a directory, list all entries; otherwise prefix-match in parent dir
	var searchDir, prefix string
	info, statErr := os.Stat(expanded)
	if statErr == nil && info.IsDir() {
		searchDir = expanded
		prefix = ""
	} else {
		searchDir = filepath.Dir(expanded)
		prefix = filepath.Base(expanded)
	}

	entries, err := os.ReadDir(searchDir)
	if err != nil {
		http.Error(w, "Failed to read directory: "+err.Error(), http.StatusNotFound)
		return
	}

	disabledPaths, err := disabledSkillPathsForChat(r.URL.Query().Get("chatId"))
	if err != nil {
		http.Error(w, "Failed to read skill state: "+err.Error(), http.StatusInternalServerError)
		return
	}

	result := make([]FileEntry, 0, len(entries))
	for _, e := range entries {
		if prefix != "" && !strings.HasPrefix(strings.ToLower(e.Name()), strings.ToLower(prefix)) {
			continue
		}
		t := "file"
		if e.IsDir() {
			t = "dir"
		}
		item := FileEntry{Name: e.Name(), Type: t}
		if e.IsDir() {
			entryPath := filepath.Join(searchDir, e.Name())
			item.HasSkill = hasDirectSkillMarkdown(entryPath)
			if item.HasSkill {
				item.SkillDisabledSelf, item.SkillDisabledInherited = skillstate.DisabledStatus(disabledPaths, entryPath)
				item.SkillDisabled = item.SkillDisabledSelf || item.SkillDisabledInherited
			}
		}
		result = append(result, item)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

type skillStateRequest struct {
	ChatID   string `json:"chatId"`
	Path     string `json:"path"`
	Disabled bool   `json:"disabled"`
}

func hasDirectSkillMarkdown(dir string) bool {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil && !info.IsDir()
}

func (p *ProxyServer) HandleSkillState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req skillStateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": "invalid request body"})
		return
	}
	req.ChatID = strings.TrimSpace(req.ChatID)
	req.Path = skillstate.NormalizePath(req.Path)
	if req.ChatID == "" || req.Path == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": "chatId and path are required"})
		return
	}
	info, err := os.Stat(req.Path)
	if err != nil || !info.IsDir() || !hasDirectSkillMarkdown(req.Path) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": "path must be a skill directory"})
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	paths, err := skillstate.SetDisabled(db, req.ChatID, req.Path, req.Disabled)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	selfDisabled, inheritedDisabled := skillstate.DisabledStatus(paths, req.Path)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":            0,
		"chatId":            req.ChatID,
		"path":              req.Path,
		"disabled":          selfDisabled || inheritedDisabled,
		"disabledSelf":      selfDisabled,
		"disabledInherited": inheritedDisabled,
		"disabledPaths":     paths,
	})
}

// ResolveCaseInsensitive resolves a path with case-insensitive matching for each segment.
func ResolveCaseInsensitive(target string) (string, error) {
	expanded, err := ExpandPath(target)
	if err != nil {
		return "", err
	}
	// If exact path exists, use it directly
	if _, err := os.Stat(expanded); err == nil {
		return expanded, nil
	}
	// Walk each segment case-insensitively
	parts := strings.Split(filepath.Clean(expanded), string(filepath.Separator))
	resolved := string(filepath.Separator)
	for _, part := range parts {
		if part == "" {
			continue
		}
		entries, err := os.ReadDir(resolved)
		if err != nil {
			return "", fmt.Errorf("cannot read %s: %w", resolved, err)
		}
		found := false
		for _, e := range entries {
			if strings.EqualFold(e.Name(), part) {
				resolved = filepath.Join(resolved, e.Name())
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("not found: %s in %s", part, resolved)
		}
	}
	return resolved, nil
}

func resolveCaseInsensitiveUnderRoot(root, relPath string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	cleanRel := filepath.Clean(normalizeQuotedPathArg(relPath))
	if cleanRel == "." || cleanRel == "" {
		return rootAbs, nil
	}
	if filepath.IsAbs(cleanRel) {
		return "", fmt.Errorf("absolute path is not allowed")
	}
	parts := strings.Split(cleanRel, string(filepath.Separator))
	resolved := rootAbs
	for idx, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", fmt.Errorf("path escapes workspace")
		}
		exact := filepath.Join(resolved, part)
		if _, err := os.Stat(exact); err == nil {
			resolved = exact
			continue
		}
		entries, err := os.ReadDir(resolved)
		if err != nil {
			if os.IsNotExist(err) {
				return exact, nil
			}
			return "", err
		}
		matched := false
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), part) {
				resolved = filepath.Join(resolved, entry.Name())
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		remaining := filepath.Join(parts[idx:]...)
		return filepath.Join(resolved, remaining), nil
	}
	return resolved, nil
}

func ensurePathWithinRoot(root, target string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// ensureWritablePathWithinRoot validates the real, existing parent directory
// before a write. A lexical child of root may still escape through a symlinked
// directory, so reject that case and an existing target symlink.
func ensureWritablePathWithinRoot(root, target string) bool {
	if !ensurePathWithinRoot(root, target) {
		return false
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	parent := filepath.Dir(filepath.Clean(target))
	for {
		resolvedParent, err := filepath.EvalSymlinks(parent)
		if err == nil {
			if !ensurePathWithinRoot(resolvedRoot, resolvedParent) {
				return false
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false
		}
		nextParent := filepath.Dir(parent)
		if nextParent == parent {
			return false
		}
		parent = nextParent
	}
	if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false
	}
	return true
}

func buildKnowledgeTree(root string) (*knowledgeTreeNode, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("knowledge path is not a directory: %s", root)
	}

	var walk func(string) (*knowledgeTreeNode, error)
	walk = func(path string) (*knowledgeTreeNode, error) {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		node := &knowledgeTreeNode{Name: info.Name()}
		if !info.IsDir() {
			return node, nil
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		sort.Slice(entries, func(i, j int) bool {
			left, right := entries[i], entries[j]
			if left.IsDir() != right.IsDir() {
				return left.IsDir()
			}
			return strings.ToLower(left.Name()) < strings.ToLower(right.Name())
		})
		for _, entry := range entries {
			child, err := walk(filepath.Join(path, entry.Name()))
			if err != nil {
				return nil, err
			}
			node.Children = append(node.Children, child)
		}
		return node, nil
	}

	return walk(root)
}

func renderKnowledgeTree(node *knowledgeTreeNode) string {
	if node == nil {
		return ""
	}
	var lines []string
	lines = append(lines, node.Name+"/")
	var writeChildren func(children []*knowledgeTreeNode, prefix string)
	writeChildren = func(children []*knowledgeTreeNode, prefix string) {
		for i, child := range children {
			last := i == len(children)-1
			branch := "|-- "
			nextPrefix := prefix + "|   "
			if last {
				branch = "`-- "
				nextPrefix = prefix + "    "
			}
			label := child.Name
			if len(child.Children) > 0 {
				label += "/"
			}
			lines = append(lines, prefix+branch+label)
			if len(child.Children) > 0 {
				writeChildren(child.Children, nextPrefix)
			}
		}
	}
	writeChildren(node.Children, "")
	return strings.Join(lines, "\n") + "\n"
}

func knowledgeRelativePath(requestPath string) (string, error) {
	decoded, err := url.PathUnescape(requestPath)
	if err != nil {
		return "", fmt.Errorf("invalid path: %w", err)
	}
	trimmed := strings.TrimPrefix(decoded, "/knowledge")
	trimmed = strings.TrimPrefix(trimmed, "/")
	if trimmed == "" {
		return ".", nil
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "." {
		return ".", nil
	}
	if filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes knowledge root")
	}
	return cleaned, nil
}

// HandleKnowledge serves /knowledge and /knowledge/... from the configured agent knowledge directory.
func (p *ProxyServer) HandleKnowledge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root, err := proxyKnowledgeRoot(p.AgentDir)
	if err != nil {
		http.Error(w, "Failed to resolve knowledge dir: "+err.Error(), http.StatusInternalServerError)
		return
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "Knowledge not found", http.StatusNotFound)
			return
		}
		http.Error(w, "Failed to access knowledge dir: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if !info.IsDir() {
		http.Error(w, "Knowledge path is not a directory", http.StatusInternalServerError)
		return
	}

	relPath, err := knowledgeRelativePath(r.URL.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	target := filepath.Join(root, relPath)
	if !ensurePathWithinRoot(root, target) {
		http.Error(w, "path escapes knowledge root", http.StatusBadRequest)
		return
	}

	targetInfo, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "Failed to access knowledge target: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if targetInfo.IsDir() {
		tree, err := buildKnowledgeTree(target)
		if err != nil {
			http.Error(w, "Failed to build knowledge tree: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, renderKnowledgeTree(tree))
		return
	}

	http.ServeFile(w, r, target)
}

// HandleKnowledgeLastUpdate serves /knowledge_lastUpdate with the formatted knowledge last update time.
func (p *ProxyServer) HandleKnowledgeLastUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	db, err := knowledgecore.OpenSharedDB(proxyAppDir())
	if err != nil {
		http.Error(w, "Failed to open knowledge runtime: "+err.Error(), http.StatusInternalServerError)
		return
	}
	lastUpdate, err := knowledgecore.GetLastUpdateForAgent(db, agentID)
	if err != nil {
		http.Error(w, "Failed to load knowledge last update: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, time.UnixMilli(lastUpdate).In(time.Local).Format("2006-01-02 15:04"))
}

// HandleKnowledgePath serves /knowledge_path with the absolute knowledge directory path.
func (p *ProxyServer) HandleKnowledgePath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root, err := proxyKnowledgeRoot(p.AgentDir)
	if err != nil {
		http.Error(w, "Failed to resolve knowledge dir: "+err.Error(), http.StatusInternalServerError)
		return
	}
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	target := root
	if agentID != "" {
		target, err = proxyKnowledgeDirForAgent(p.AgentDir, agentID)
		if err != nil {
			http.Error(w, "Failed to resolve agent knowledge dir: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		http.Error(w, "Failed to create knowledge dir: "+err.Error(), http.StatusInternalServerError)
		return
	}
	info, err := os.Stat(target)
	if err != nil {
		http.Error(w, "Failed to access knowledge dir: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if !info.IsDir() {
		http.Error(w, "Knowledge path is not a directory", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, target)
}

func (p *ProxyServer) resolveFileTarget(agentID, filePath string) (string, error) {
	rawPath := normalizeQuotedPathArg(filePath)
	if rawPath == "" {
		return "", fmt.Errorf("file is required")
	}
	expandedPath, err := ExpandPath(rawPath)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(expandedPath) {
		resolved, err := ResolveCaseInsensitive(expandedPath)
		if err != nil {
			return "", err
		}
		return resolved, nil
	}
	cleanRel := filepath.Clean(rawPath)
	if cleanRel == "." || cleanRel == "" {
		return "", fmt.Errorf("file is required")
	}
	if cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes workspace")
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return "", fmt.Errorf("agentId is required for relative path")
	}
	workspace, err := p.getWorkspaceByAgentID(agentID)
	if err != nil {
		return "", err
	}
	resolved, err := resolveCaseInsensitiveUnderRoot(workspace, cleanRel)
	if err != nil {
		return "", err
	}
	if !ensurePathWithinRoot(workspace, resolved) {
		return "", fmt.Errorf("path escapes workspace")
	}
	return resolved, nil
}

func fileLastUpdateDuration(path string, now time.Time) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	diff := now.Sub(info.ModTime())
	return diff.Milliseconds(), nil
}

func (p *ProxyServer) HandleFileLastUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	filePath := strings.TrimSpace(r.URL.Query().Get("file"))
	agentID := strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("agentId"), r.URL.Query().Get("agent")))
	resolved, err := p.resolveFileTarget(agentID, filePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	lastUpdate, err := fileLastUpdateDuration(resolved, time.Now())
	if err != nil {
		status := http.StatusInternalServerError
		if os.IsNotExist(err) {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, strconv.FormatInt(lastUpdate, 10))
}

// DataResponse is the JSON response for /api/data.
type DataResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Status  int    `json:"status"`
}

// binaryExts lists file extensions considered binary (images, multimedia, etc.)
var binaryExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".ico": true, ".webp": true, ".svg": true, ".tiff": true, ".tif": true,
	".mp3": true, ".mp4": true, ".avi": true, ".mov": true, ".wmv": true, ".flv": true, ".mkv": true, ".webm": true, ".wav": true, ".flac": true, ".aac": true, ".ogg": true,
	".zip": true, ".tar": true, ".gz": true, ".rar": true, ".7z": true, ".bz2": true,
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".bin": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".eot": true,
}

func isBinaryFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return binaryExts[ext]
}

func writeDataResponse(w http.ResponseWriter, resp DataResponse) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// HandleData serves GET /api/data?path=xxx, returning file content as JSON.
func (p *ProxyServer) HandleData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	filePath := r.URL.Query().Get("path")
	if filePath == "" {
		writeDataResponse(w, DataResponse{Path: "", Content: "path is required", Status: 1})
		return
	}

	resolved, err := ResolveCaseInsensitive(filePath)
	if err != nil {
		writeDataResponse(w, DataResponse{Path: filePath, Content: "文件不存在: " + err.Error(), Status: 1})
		return
	}

	info, err := os.Stat(resolved)
	if err != nil {
		writeDataResponse(w, DataResponse{Path: resolved, Content: "无法访问: " + err.Error(), Status: 1})
		return
	}
	if info.IsDir() {
		writeDataResponse(w, DataResponse{Path: resolved, Content: "不支持读取目录", Status: 1})
		return
	}
	if isBinaryFile(resolved) {
		writeDataResponse(w, DataResponse{Path: resolved, Content: "不支持读取二进制文件", Status: 1})
		return
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		writeDataResponse(w, DataResponse{Path: resolved, Content: "读取失败: " + err.Error(), Status: 1})
		return
	}

	writeDataResponse(w, DataResponse{Path: resolved, Content: string(data), Status: 0})
}

// HandleWorkspace serves GET /api/workspace?agentId=xxx, returning the agent's workspace path.
type urlPreviewProbeResponse struct {
	OK      bool   `json:"ok"`
	Content string `json:"content,omitempty"`
	URL     string `json:"url,omitempty"`
	Status  int    `json:"status"`
}

func writeURLPreviewProbeResponse(w http.ResponseWriter, resp urlPreviewProbeResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func normalizeURLPreviewProbeTarget(raw string) (*url.URL, error) {
	target := strings.TrimSpace(raw)
	if target == "" {
		return nil, fmt.Errorf("url is required")
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, fmt.Errorf("url is invalid: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("only http(s) url is supported")
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return nil, fmt.Errorf("url host is required")
	}
	return parsed, nil
}

func urlPreviewProbeAppOrigin(r *http.Request) string {
	if r == nil {
		return ""
	}
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if proto == "" {
		if r.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		return ""
	}
	return strings.ToLower(proto) + "://" + strings.ToLower(host)
}

func urlPreviewProbeOrigin(raw *url.URL) string {
	if raw == nil || strings.TrimSpace(raw.Scheme) == "" || strings.TrimSpace(raw.Host) == "" {
		return ""
	}
	return strings.ToLower(raw.Scheme) + "://" + strings.ToLower(raw.Host)
}

func urlPreviewProbeBlockedByXFrameOptions(value, appOrigin, targetOrigin string) bool {
	for _, part := range strings.Split(value, ",") {
		fields := strings.Fields(strings.ToLower(strings.TrimSpace(part)))
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "deny":
			return true
		case "sameorigin":
			return appOrigin == "" || appOrigin != targetOrigin
		case "allow-from":
			if len(fields) < 2 {
				return true
			}
			return appOrigin == "" || fields[1] != strings.ToLower(appOrigin)
		}
	}
	return false
}

func urlPreviewProbeFrameAncestorsValue(headers []string) string {
	for _, header := range headers {
		for _, directive := range strings.Split(header, ";") {
			directive = strings.TrimSpace(directive)
			if directive == "" {
				continue
			}
			fields := strings.Fields(directive)
			if len(fields) == 0 || strings.ToLower(fields[0]) != "frame-ancestors" {
				continue
			}
			if len(fields) == 1 {
				return "'none'"
			}
			return strings.Join(fields[1:], " ")
		}
	}
	return ""
}

func urlPreviewProbeFrameAncestorsAllows(value, appOrigin, targetOrigin string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	appOrigin = strings.ToLower(strings.TrimSpace(appOrigin))
	targetOrigin = strings.ToLower(strings.TrimSpace(targetOrigin))
	appURL, _ := url.Parse(appOrigin)
	appScheme := ""
	appHost := ""
	if appURL != nil {
		appScheme = strings.ToLower(strings.TrimSpace(appURL.Scheme))
		appHost = strings.ToLower(strings.TrimSpace(appURL.Hostname()))
	}
	for _, token := range strings.Fields(strings.ToLower(value)) {
		switch token {
		case "*":
			return true
		case "'self'":
			if appOrigin != "" && appOrigin == targetOrigin {
				return true
			}
		case "'none'":
			continue
		default:
			if strings.HasSuffix(token, ":") {
				if appScheme != "" && token == appScheme+":" {
					return true
				}
				continue
			}
			if appOrigin != "" && token == appOrigin {
				return true
			}
			if appHost != "" && strings.HasPrefix(token, "*.") {
				suffix := strings.TrimPrefix(token, "*.")
				if appHost == suffix || strings.HasSuffix(appHost, "."+suffix) {
					return true
				}
			}
		}
	}
	return false
}

func inspectURLPreviewTarget(ctx context.Context, client *http.Client, target *url.URL, appOrigin string) (string, string, error) {
	if target == nil {
		return "", "", fmt.Errorf("url is required")
	}
	if client == nil {
		client = &http.Client{}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 1024)
	finalURL := target.String()
	if resp.Request != nil && resp.Request.URL != nil && strings.TrimSpace(resp.Request.URL.String()) != "" {
		finalURL = resp.Request.URL.String()
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return finalURL, fmt.Sprintf("目标网站返回 HTTP %d，无法预览", resp.StatusCode), nil
	}
	targetOrigin := ""
	if resp.Request != nil {
		targetOrigin = urlPreviewProbeOrigin(resp.Request.URL)
	}
	xfo := strings.TrimSpace(resp.Header.Get("X-Frame-Options"))
	if xfo != "" && urlPreviewProbeBlockedByXFrameOptions(xfo, appOrigin, targetOrigin) {
		return finalURL, "该站点禁止 iframe 预览（X-Frame-Options）", nil
	}
	frameAncestors := urlPreviewProbeFrameAncestorsValue(resp.Header.Values("Content-Security-Policy"))
	if frameAncestors != "" && !urlPreviewProbeFrameAncestorsAllows(frameAncestors, appOrigin, targetOrigin) {
		return finalURL, "该站点禁止 iframe 预览（CSP frame-ancestors）", nil
	}
	return finalURL, "", nil
}

// HandleURLPreviewProbe serves GET /api/url_preview_probe?url=xxx, checking whether the URL can be embedded safely.
func (p *ProxyServer) HandleURLPreviewProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	target, err := normalizeURLPreviewProbeTarget(r.URL.Query().Get("url"))
	if err != nil {
		writeURLPreviewProbeResponse(w, urlPreviewProbeResponse{Status: 1, OK: false, Content: err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	finalURL, reason, err := inspectURLPreviewTarget(ctx, p.Client, target, urlPreviewProbeAppOrigin(r))
	if err != nil {
		writeURLPreviewProbeResponse(w, urlPreviewProbeResponse{
			Status:  1,
			OK:      false,
			Content: "目标网站无法访问：" + err.Error(),
			URL:     finalURL,
		})
		return
	}
	if strings.TrimSpace(reason) != "" {
		writeURLPreviewProbeResponse(w, urlPreviewProbeResponse{Status: 1, OK: false, Content: reason, URL: finalURL})
		return
	}
	writeURLPreviewProbeResponse(w, urlPreviewProbeResponse{Status: 0, OK: true, URL: finalURL})
}

func (p *ProxyServer) HandleWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := r.URL.Query().Get("agentId")
	if agentID == "" {
		http.Error(w, "agentId is required", http.StatusBadRequest)
		return
	}
	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		log.Printf("agent scan error: %v", err)
		http.Error(w, "Failed to get agent metadata", http.StatusInternalServerError)
		return
	}
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte(a.Workspace))
			return
		}
	}
	http.Error(w, "Agent not found: "+agentID, http.StatusNotFound)
}

// EditResponse is the JSON response for /api/edit.
type EditResponse struct {
	AgentID string `json:"agentId"`
	Path    string `json:"path"`
	SavedAs string `json:"savedAs,omitempty"`
	Content string `json:"content,omitempty"`
	Status  int    `json:"status"`
}

// EditRequest is the JSON body for /api/edit.
type EditRequest struct {
	Content string                 `json:"content"`
	Media   map[string]interface{} `json:"media,omitempty"`
}

func writeEditResponse(w http.ResponseWriter, resp EditResponse) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func appendTimestampToFilename(path string, ts time.Time) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	stamp := ts.Format("20060102_150405")
	if ext == "" {
		return base + "_" + stamp
	}
	return base + "_" + stamp + ext
}

func proxyWorkspacePathIsSkillDefinition(workspace, candidate string) bool {
	skillsRoot := filepath.Join(workspace, "skills")
	rel, err := filepath.Rel(skillsRoot, candidate)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// HandleEdit serves POST /api/edit?agentId=xxx&path=yyy, writing content to a
// file under the agent's workspace or to an explicitly supplied absolute path.
func (p *ProxyServer) HandleEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agentID := r.URL.Query().Get("agentId")
	relPath := normalizeQuotedPathArg(r.URL.Query().Get("path"))
	if agentID == "" || relPath == "" {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "agentId and path are required", Status: 1})
		return
	}

	expandedPath, err := ExpandPath(relPath)
	if err != nil {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "路径解析失败: " + err.Error(), Status: 1})
		return
	}
	absolutePath := filepath.IsAbs(expandedPath)
	cleanPath := filepath.Clean(expandedPath)
	if !absolutePath {
		if strings.HasPrefix(relPath, "~") {
			writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "路径必须是相对路径或绝对路径", Status: 1})
			return
		}
		if cleanPath == "." || cleanPath == "" || cleanPath == ".." || strings.HasPrefix(cleanPath, ".."+string(filepath.Separator)) {
			writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "只支持 workspace 下的相对路径或绝对路径", Status: 1})
			return
		}
	}
	saveAsNew := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("saveAsNew")), "true")

	// Find agent workspace
	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "Agent 元数据获取失败: " + err.Error(), Status: 1})
		return
	}
	var workspace string
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			workspace = a.Workspace
			break
		}
	}
	if workspace == "" {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "Agent 不存在: " + agentID, Status: 1})
		return
	}

	targetPath := cleanPath
	if saveAsNew {
		targetPath = appendTimestampToFilename(cleanPath, time.Now())
	}

	var resolved string
	if absolutePath {
		// Absolute paths are explicitly requested by the caller and are not
		// constrained to the Agent workspace. Keep the cleaned path as-is so
		// missing files and parent directories can be created normally.
		resolved = targetPath
	} else {
		resolved, err = resolveCaseInsensitiveUnderRoot(workspace, targetPath)
		if err != nil {
			writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "路径解析失败: " + err.Error(), Status: 1})
			return
		}
		if !ensurePathWithinRoot(workspace, resolved) {
			writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "只支持 workspace 下的相对路径或绝对路径", Status: 1})
			return
		}
	}

	// Check if target is a directory
	if info, err := os.Stat(resolved); err == nil && info.IsDir() {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "不支持写入目录", Status: 1})
		return
	}

	// Read request body
	var req EditRequest
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "读取请求体失败", Status: 1})
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "请求体格式错误", Status: 1})
		return
	}

	// Ensure parent directory exists
	dir := filepath.Dir(resolved)
	if err := os.MkdirAll(dir, 0755); err != nil {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "创建目录失败: " + err.Error(), Status: 1})
		return
	}

	var writeData []byte
	if isBinaryFile(resolved) {
		decoded, err := base64.StdEncoding.DecodeString(req.Content)
		if err != nil {
			writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "二进制内容不是合法的 base64", Status: 1})
			return
		}
		writeData = decoded
	} else {
		writeData = []byte(req.Content)
	}

	// Write file
	if err := os.WriteFile(resolved, writeData, 0644); err != nil {
		writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, Content: "写入失败: " + err.Error(), Status: 1})
		return
	}
	if proxyWorkspacePathIsSkillDefinition(workspace, resolved) {
		if err := agentcore.RefreshSkillMetadataForAgent(workspace); err != nil {
			log.Printf("WARN refresh Agent skills after edit failed agent=%s: %v", agentID, err)
		}
		flushAgentCache()
	}

	writeEditResponse(w, EditResponse{AgentID: agentID, Path: relPath, SavedAs: resolved, Status: 0})
}

// DelResponse is the JSON response for /api/del.
type DelResponse struct {
	AgentID string `json:"agentId"`
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`
	Status  int    `json:"status"`
}

func writeDelResponse(w http.ResponseWriter, resp DelResponse) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// HandleDel serves GET /api/del?agentId=xxx&path=yyy, deleting a file or directory under the agent's workspace.
func (p *ProxyServer) HandleDel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agentID := r.URL.Query().Get("agentId")
	relPath := normalizeQuotedPathArg(r.URL.Query().Get("path"))
	if agentID == "" || relPath == "" {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "agentId and path are required", Status: 1})
		return
	}

	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "~") {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "只支持相对路径", Status: 1})
		return
	}

	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "Agent 元数据获取失败: " + err.Error(), Status: 1})
		return
	}
	var workspace string
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			workspace = a.Workspace
			break
		}
	}
	if workspace == "" {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "Agent 不存在: " + agentID, Status: 1})
		return
	}

	fullPath := filepath.Join(workspace, relPath)
	resolved, err := ResolveCaseInsensitive(fullPath)
	if err != nil {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "不存在: " + err.Error(), Status: 1})
		return
	}

	if _, err := os.Stat(resolved); err != nil {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "不存在: " + err.Error(), Status: 1})
		return
	}

	// RemoveAll handles both files and directories (recursive)
	if err := os.RemoveAll(resolved); err != nil {
		writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Content: "删除失败: " + err.Error(), Status: 1})
		return
	}
	if proxyWorkspacePathIsSkillDefinition(workspace, resolved) {
		if err := agentcore.RefreshSkillMetadataForAgent(workspace); err != nil {
			log.Printf("WARN refresh Agent skills after delete failed agent=%s: %v", agentID, err)
		}
		flushAgentCache()
	}

	writeDelResponse(w, DelResponse{AgentID: agentID, Path: relPath, Status: 0})
}

// RawResponse is the JSON response for /api/raw.
type RawResponse struct {
	AgentID string `json:"agentId"`
	Path    string `json:"path"`
	Content string `json:"content"`
	Status  int    `json:"status"`
}

func writeRawResponse(w http.ResponseWriter, resp RawResponse) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// HandleRaw serves GET /api/raw?agentId=xxx&path=yyy, returning base64-encoded file content.
func (p *ProxyServer) HandleRaw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agentID := r.URL.Query().Get("agentId")
	pathParam := normalizeQuotedPathArg(r.URL.Query().Get("path"))
	if agentID == "" || pathParam == "" {
		writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "agentId and path are required", Status: 1})
		return
	}

	var resolved string
	expandedPath, err := ExpandPath(pathParam)
	if err != nil {
		writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "路径解析失败: " + err.Error(), Status: 1})
		return
	}
	if filepath.IsAbs(expandedPath) {
		resolvedPath, resolveErr := ResolveCaseInsensitive(expandedPath)
		if resolveErr != nil {
			writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "文件不存在: " + resolveErr.Error(), Status: 1})
			return
		}
		resolved = resolvedPath
	} else {
		cleanRelPath := filepath.Clean(pathParam)
		if cleanRelPath == "." || cleanRelPath == "" || cleanRelPath == ".." || strings.HasPrefix(cleanRelPath, ".."+string(filepath.Separator)) {
			writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "只支持 workspace 下的相对路径", Status: 1})
			return
		}

		metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
		if err != nil {
			writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "Agent 元数据获取失败: " + err.Error(), Status: 1})
			return
		}
		var workspace string
		for _, a := range metadata.Agents {
			if a.AgentID == agentID {
				workspace = a.Workspace
				break
			}
		}
		if workspace == "" {
			writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "Agent 不存在: " + agentID, Status: 1})
			return
		}

		resolvedPath, resolveErr := resolveCaseInsensitiveUnderRoot(workspace, cleanRelPath)
		if resolveErr != nil {
			writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "文件不存在: " + resolveErr.Error(), Status: 1})
			return
		}
		resolved = resolvedPath
		if !ensurePathWithinRoot(workspace, resolved) {
			writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "只支持 workspace 下的相对路径", Status: 1})
			return
		}
	}

	info, err := os.Stat(resolved)
	if err != nil {
		writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "文件不存在: " + err.Error(), Status: 1})
		return
	}
	if info.IsDir() {
		writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "不支持读取目录", Status: 1})
		return
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: "读取失败: " + err.Error(), Status: 1})
		return
	}

	encoded := base64.StdEncoding.EncodeToString(data)
	writeRawResponse(w, RawResponse{AgentID: agentID, Path: pathParam, Content: encoded, Status: 0})
}

// ═══════════════════════════════════════════════════════════════════════════
// Heartbeat status tracking
// ═══════════════════════════════════════════════════════════════════════════

type HeartbeatStatus struct {
	mu            sync.Mutex
	LastTimestamp int64 `json:"lastTimestamp"`
	Status        int   `json:"status"` // 0=success, 1=failure
}

var hbStatus HeartbeatStatus

// RecordHeartbeat records the result of a heartbeat attempt.
// status: 0=success no task, 1=failure, 2=success with task
func RecordHeartbeat(status int) {
	hbStatus.mu.Lock()
	defer hbStatus.mu.Unlock()
	hbStatus.LastTimestamp = time.Now().UnixMilli()
	hbStatus.Status = status
}

// HandleHeartbeat serves GET /api/heartbeat, returning the last heartbeat time and status.
func (p *ProxyServer) HandleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	hbStatus.mu.Lock()
	resp := struct {
		LastTimestamp int64 `json:"lastTimestamp"`
		Status        int   `json:"status"`
	}{
		LastTimestamp: hbStatus.LastTimestamp,
		Status:        hbStatus.Status,
	}
	hbStatus.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func handleProxyLogCleanupStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snapshot := proxyLogRetentionManager.Snapshot()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":                    0,
		"checked":                   snapshot.Checked,
		"running":                   snapshot.Running,
		"message":                   firstNonEmpty(snapshot.Message, logretention.DefaultMessage),
		"retentionHours":            snapshot.RetentionHours,
		"cutoff":                    snapshot.Cutoff,
		"startedAt":                 snapshot.StartedAt,
		"finishedAt":                snapshot.FinishedAt,
		"deletedAgentMessageLog":    snapshot.DeletedAgentMessageLog,
		"deletedChatLog":            snapshot.DeletedChatLog,
		"deletedCmdLog":             snapshot.DeletedCmdLog,
		"deletedChatHistoryMessage": snapshot.DeletedChatHistoryMessage,
		"error":                     snapshot.Error,
	})
}

// copyDir recursively copies a directory.
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			info, infoErr := d.Info()
			if infoErr != nil {
				return infoErr
			}
			return os.MkdirAll(target, info.Mode().Perm())
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func (p *ProxyServer) resolveDefaultDir() string {
	if p != nil {
		if value := strings.TrimSpace(p.DefaultDir); value != "" {
			return value
		}
	}
	if value := configuredProxyStringValue("default-dir"); value != "" {
		if abs, err := filepath.Abs(value); err == nil {
			return abs
		}
		return filepath.Clean(value)
	}
	appDir := proxyAppDir()
	if appDir == "" {
		return ""
	}
	return filepath.Join(appDir, "config")
}

// HandleAgentInit serves GET /api/agent/init?name=xxx, creating a new agent directory.
func (p *ProxyServer) HandleAgentInit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "name is required"})
		return
	}
	// Validate name: no spaces, valid directory name
	if strings.ContainsAny(name, " /\\:*?\"<>|") {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "name contains invalid characters"})
		return
	}

	agentDir := filepath.Join(p.AgentDir, name)
	if _, err := os.Stat(agentDir); err == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent already exists: " + name})
		return
	}

	if err := os.MkdirAll(agentDir, 0755); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "failed to create directory: " + err.Error()})
		return
	}
	defaultDir := p.resolveDefaultDir()
	info, err := os.Stat(defaultDir)
	if err != nil {
		_ = os.RemoveAll(agentDir)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "default-dir unavailable: " + err.Error()})
		return
	}
	if !info.IsDir() {
		_ = os.RemoveAll(agentDir)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "default-dir is not a directory: " + defaultDir})
		return
	}
	if err := copyDir(defaultDir, agentDir); err != nil {
		_ = os.RemoveAll(agentDir)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "failed to copy default-dir: " + err.Error()})
		return
	}
	if err := agentcore.UpdateAutoUpdateDisable(agentDir, boolPtr(true), boolPtr(true)); err != nil {
		_ = os.RemoveAll(agentDir)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "failed to initialize auto-update locks: " + err.Error()})
		return
	}

	// Flush agent cache
	flushAgentCache()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "name": name, "path": agentDir})
}

func boolPtr(value bool) *bool { return &value }

func writeAgentJSONResponse(w http.ResponseWriter, statusCode int, payload map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

// HandleAgentAutoUpdateDisable updates one persistent Agent-level lock.
func (p *ProxyServer) HandleAgentAutoUpdateDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
		if agentID == "" {
			writeAgentJSONResponse(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "agentId is required"})
			return
		}
		metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
		if err != nil {
			writeAgentJSONResponse(w, http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "agent metadata error: " + err.Error()})
			return
		}
		agent := findAgent(metadata.Agents, agentID)
		if agent == nil {
			writeAgentJSONResponse(w, http.StatusNotFound, map[string]interface{}{"status": 1, "content": "agent not found: " + agentID})
			return
		}
		writeAgentJSONResponse(w, http.StatusOK, map[string]interface{}{"status": 0, "agentId": agentID, "soul_update_disable": agent.SoulUpdateDisable, "user_update_disable": agent.UserUpdateDisable})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	if agentID == "" {
		writeAgentJSONResponse(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "agentId is required"})
		return
	}
	var payload struct {
		File     string `json:"file"`
		Disabled *bool  `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Disabled == nil {
		writeAgentJSONResponse(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "file and disabled are required"})
		return
	}
	file := strings.TrimSpace(payload.File)
	if filepath.Base(file) != file || (!strings.EqualFold(file, "SOUL.md") && !strings.EqualFold(file, "USER.md")) {
		writeAgentJSONResponse(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "file must be Soul.md or User.md"})
		return
	}
	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		writeAgentJSONResponse(w, http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "agent metadata error: " + err.Error()})
		return
	}
	agent := findAgent(metadata.Agents, agentID)
	if agent == nil {
		writeAgentJSONResponse(w, http.StatusNotFound, map[string]interface{}{"status": 1, "content": "agent not found: " + agentID})
		return
	}
	var soul, user *bool
	if strings.EqualFold(file, "SOUL.md") {
		soul = payload.Disabled
	} else {
		user = payload.Disabled
	}
	if err := agentcore.UpdateAutoUpdateDisable(agent.Workspace, soul, user); err != nil {
		writeAgentJSONResponse(w, http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	flushAgentCache()
	writeAgentJSONResponse(w, http.StatusOK, map[string]interface{}{"status": 0, "agentId": agentID, "file": file, "disabled": *payload.Disabled})
}

// HandleAgentDelete serves GET /api/agent/delete?name=xxx, deleting an agent directory.
func (p *ProxyServer) HandleAgentDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "name is required"})
		return
	}
	if strings.ContainsAny(name, " /\\:*?\"<>|") {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "name contains invalid characters"})
		return
	}
	agentDir := filepath.Join(p.AgentDir, name)
	info, err := os.Stat(agentDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "stat agent failed: " + err.Error()})
		return
	}
	if err == nil && !info.IsDir() {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent not found: " + name})
		return
	}
	if err == nil {
		if err := os.RemoveAll(agentDir); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "delete failed: " + err.Error()})
			return
		}
	}
	db, err := getDataDB()
	if err == nil {
		if _, _, cleanupErr := deleteAgentCronData(db, name); cleanupErr != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "cleanup cron failed: " + cleanupErr.Error()})
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Printf("agent delete cleanup db skipped for %s: %v", name, err)
	}
	flushAgentCache()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "name": name})
}

func normalizeAgentCreatePath(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fmt.Errorf("name is required")
	}
	if strings.HasPrefix(trimmed, "~") {
		return "", fmt.Errorf("name escapes workspace")
	}
	parts := strings.Split(trimmed, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("name escapes workspace")
		}
		if strings.ContainsAny(part, " \\:*?\"<>|") {
			return "", fmt.Errorf("name contains invalid characters")
		}
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "." || cleaned == "" || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("name escapes workspace")
	}
	return cleaned, nil
}

// HandleAgentCreate serves GET /api/agent/create?agentId=xxx&name=yyy&type=zzz
func (p *ProxyServer) HandleAgentCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := r.URL.Query().Get("agentId")
	name := r.URL.Query().Get("name")
	createType := r.URL.Query().Get("type") // 0=dir, 1=file
	if agentID == "" || name == "" || createType == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agentId, name and type are required"})
		return
	}
	cleanName, err := normalizeAgentCreatePath(name)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	// Find agent workspace
	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent metadata error: " + err.Error()})
		return
	}
	var workspace string
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			workspace = a.Workspace
			break
		}
	}
	if workspace == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent not found: " + agentID})
		return
	}
	target := filepath.Join(workspace, cleanName)
	if _, err := os.Stat(target); err == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "already exists: " + cleanName})
		return
	}
	if createType == "0" {
		// Create directory
		if err := os.MkdirAll(target, 0755); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "create dir failed: " + err.Error()})
			return
		}
	} else {
		// Create file
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "create parent dir failed: " + err.Error()})
			return
		}
		if err := os.WriteFile(target, []byte(""), 0644); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "create file failed: " + err.Error()})
			return
		}
	}
	flushAgentCache()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "agentId": agentID, "name": cleanName, "type": createType})
}

// resolveUploadDestination keeps uploads inside an Agent workspace. A caller
// may explicitly name an existing relative directory with the dest query
// parameter. When preferTmp is set, use that directory's existing tmp child.
// Without a destination, use the workspace tmp and fall back to its root.
func resolveUploadDestination(workspace, requestedDest string, hasRequestedDest, preferTmp bool) (string, error) {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve workspace directory failed: %w", err)
	}
	if hasRequestedDest {
		cleanDest := filepath.Clean(filepath.FromSlash(requestedDest))
		if filepath.IsAbs(cleanDest) || cleanDest == ".." || strings.HasPrefix(cleanDest, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("invalid upload destination")
		}
		destination := workspaceAbs
		if cleanDest != "." && cleanDest != "" {
			destination = filepath.Join(workspaceAbs, cleanDest)
		}
		info, err := os.Stat(destination)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("upload destination does not exist")
			}
			return "", fmt.Errorf("read upload destination failed: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("upload destination is not a directory")
		}
		if destination != workspaceAbs && !ensureWritablePathWithinRoot(workspaceAbs, destination) {
			return "", fmt.Errorf("invalid upload destination")
		}
		if preferTmp {
			tmpDir := filepath.Join(destination, "tmp")
			if info, err := os.Stat(tmpDir); err == nil && info.IsDir() && ensureWritablePathWithinRoot(workspaceAbs, tmpDir) {
				return tmpDir, nil
			}
		}
		return destination, nil
	}

	tmpDir := filepath.Join(workspaceAbs, "tmp")
	if info, err := os.Stat(tmpDir); err == nil && info.IsDir() && ensureWritablePathWithinRoot(workspaceAbs, tmpDir) {
		return tmpDir, nil
	}
	return workspaceAbs, nil
}

// HandleUpload serves POST /api/upload, uploading files/folders to an agent workspace directory.
func (p *ProxyServer) HandleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agentID := r.URL.Query().Get("agentId")
	if agentID == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agentId is required"})
		return
	}

	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent metadata error: " + err.Error()})
		return
	}
	var workspace string
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			workspace = a.Workspace
			break
		}
	}
	if workspace == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent not found: " + agentID})
		return
	}

	_, hasRequestedDest := r.URL.Query()["dest"]
	preferTmp := r.URL.Query().Get("preferTmp") == "1"
	uploadDir, err := resolveUploadDestination(workspace, r.URL.Query().Get("dest"), hasRequestedDest, preferTmp)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}

	// Parse multipart form (max 200MB)
	if err := r.ParseMultipartForm(200 << 20); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "parse form failed: " + err.Error()})
		return
	}

	var uploaded []string
	var paths []string
	if pj := r.MultipartForm.Value["pathsJson"]; len(pj) > 0 {
		json.Unmarshal([]byte(pj[0]), &paths)
	}
	fileHeaders := r.MultipartForm.File["files"]
	for i, fh := range fileHeaders {
		relPath := fh.Filename
		if i < len(paths) && paths[i] != "" {
			relPath = paths[i]
		}
		cleanRelPath := filepath.Clean(filepath.FromSlash(relPath))
		if cleanRelPath == "." || cleanRelPath == "" || cleanRelPath == ".." || filepath.IsAbs(cleanRelPath) || strings.HasPrefix(cleanRelPath, ".."+string(filepath.Separator)) {
			continue
		}
		destPath := filepath.Join(uploadDir, cleanRelPath)
		if !ensureWritablePathWithinRoot(uploadDir, destPath) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			continue
		}

		src, err := fh.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(src)
		src.Close()
		if err != nil {
			continue
		}
		if err := os.WriteFile(destPath, data, 0644); err != nil {
			continue
		}
		uploaded = append(uploaded, filepath.ToSlash(cleanRelPath))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "agentId": agentID, "files": uploaded, "dest": uploadDir})
}

// AgentConfig represents the config.json structure.
type AgentConfig struct {
	Description   string                 `json:"description"`
	Thinking      bool                   `json:"thinking"`
	RouterDisable bool                   `json:"router_disable"`
	Media         map[string]interface{} `json:"media,omitempty"`
}

type tokenConfig struct {
	Token            string `json:"token"`
	BaseURL          string `json:"__url"`
	ModelBase        string `json:"__model"`
	ModelFast        string `json:"__model_fast"`
	ModelThinking    string `json:"__model_thinking"`
	ModelMultiInput  string `json:"__model_multi_input"`
	ModelMultiOutput string `json:"__model_multi_output"`
	CustomCleared    bool   `json:"__custom_cleared"`
}

type tokenPayload struct {
	Model            string                 `json:"model"`
	Token            string                 `json:"token"`
	BaseURL          string                 `json:"__url"`
	ModelBase        string                 `json:"__model"`
	ModelFast        string                 `json:"__model_fast"`
	ModelThinking    string                 `json:"__model_thinking"`
	ModelMultiInput  string                 `json:"__model_multi_input"`
	ModelMultiOutput string                 `json:"__model_multi_output"`
	CustomCleared    bool                   `json:"__custom_cleared"`
	Models           map[string]interface{} `json:"models"`
	RemovedModels    []string               `json:"removedModels"`
}

type configActionPayload struct {
	Action string `json:"action"`
	Model  string `json:"model"`
}

func ensureTokenStore(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("token store database is not ready")
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS token_store (model TEXT PRIMARY KEY, token TEXT NOT NULL DEFAULT '', __url TEXT NOT NULL DEFAULT '', __model TEXT NOT NULL DEFAULT '', __model_fast TEXT NOT NULL DEFAULT '', __model_thinking TEXT NOT NULL DEFAULT '', __model_multi_input TEXT NOT NULL DEFAULT '', __model_multi_output TEXT NOT NULL DEFAULT '', __custom_cleared INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS proxy_agent_provider_log (id INTEGER PRIMARY KEY AUTOINCREMENT, agent_id TEXT NOT NULL DEFAULT '', chat_id TEXT NOT NULL DEFAULT '', model TEXT NOT NULL, token TEXT NOT NULL DEFAULT '', action TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_proxy_agent_provider_log_agent_chat_time ON proxy_agent_provider_log(agent_id, chat_id, updated_at)`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_proxy_agent_provider_log_model_time ON proxy_agent_provider_log(model, updated_at)`)
	return err
}

func normalizeTokenConfig(cfg tokenConfig) tokenConfig {
	return tokenConfig{
		Token:            strings.TrimSpace(cfg.Token),
		BaseURL:          strings.TrimSpace(cfg.BaseURL),
		ModelBase:        strings.TrimSpace(cfg.ModelBase),
		ModelFast:        strings.TrimSpace(cfg.ModelFast),
		ModelThinking:    strings.TrimSpace(cfg.ModelThinking),
		ModelMultiInput:  strings.TrimSpace(cfg.ModelMultiInput),
		ModelMultiOutput: strings.TrimSpace(cfg.ModelMultiOutput),
		CustomCleared:    cfg.CustomCleared,
	}
}

func tokenConfigFromMap(raw map[string]interface{}) tokenConfig {
	cfg := tokenConfig{}
	if raw == nil {
		return cfg
	}
	if value, ok := raw["token"].(string); ok {
		cfg.Token = value
	}
	if value, ok := raw["__url"].(string); ok {
		cfg.BaseURL = value
	}
	if value, ok := raw["__model"].(string); ok {
		cfg.ModelBase = value
	}
	if value, ok := raw["__model_fast"].(string); ok {
		cfg.ModelFast = value
	}
	if value, ok := raw["__model_thinking"].(string); ok {
		cfg.ModelThinking = value
	}
	if value, ok := raw["__model_multi_input"].(string); ok {
		cfg.ModelMultiInput = value
	}
	if value, ok := raw["__model_multi_output"].(string); ok {
		cfg.ModelMultiOutput = value
	}
	if value, ok := raw["__custom_cleared"].(bool); ok {
		cfg.CustomCleared = value
	}
	return normalizeTokenConfig(cfg)
}

func tokenConfigFromValue(raw interface{}) tokenConfig {
	switch value := raw.(type) {
	case string:
		return normalizeTokenConfig(tokenConfig{Token: value})
	case map[string]interface{}:
		return tokenConfigFromMap(value)
	default:
		return tokenConfig{}
	}
}

func readTokenStore(db *sql.DB) (map[string]tokenConfig, map[string]string, error) {
	if err := ensureTokenStore(db); err != nil {
		return nil, nil, err
	}
	rows, err := db.Query(`SELECT model, token, __url, __model, __model_fast, __model_thinking, __model_multi_input, __model_multi_output, __custom_cleared, updated_at FROM token_store ORDER BY model`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	models := make(map[string]tokenConfig)
	updatedAt := make(map[string]string)
	for rows.Next() {
		var model string
		var cfg tokenConfig
		var ts string
		if err := rows.Scan(&model, &cfg.Token, &cfg.BaseURL, &cfg.ModelBase, &cfg.ModelFast, &cfg.ModelThinking, &cfg.ModelMultiInput, &cfg.ModelMultiOutput, &cfg.CustomCleared, &ts); err != nil {
			return nil, nil, err
		}
		model = sharedutil.NormalizeTokenModelName(model)
		if model == "" {
			continue
		}
		models[model] = normalizeTokenConfig(cfg)
		updatedAt[model] = ts
	}
	return models, updatedAt, rows.Err()
}

func normalizeTokenPayload(payload tokenPayload) map[string]tokenConfig {
	models := make(map[string]tokenConfig)
	for model, raw := range payload.Models {
		model = sharedutil.NormalizeTokenModelName(model)
		cfg := tokenConfigFromValue(raw)
		if model == "" || cfg.Token == "" {
			continue
		}
		models[model] = cfg
	}
	model := sharedutil.NormalizeTokenModelName(payload.Model)
	cfg := normalizeTokenConfig(tokenConfig{
		Token:            payload.Token,
		BaseURL:          payload.BaseURL,
		ModelBase:        payload.ModelBase,
		ModelFast:        payload.ModelFast,
		ModelThinking:    payload.ModelThinking,
		ModelMultiInput:  payload.ModelMultiInput,
		ModelMultiOutput: payload.ModelMultiOutput,
		CustomCleared:    payload.CustomCleared,
	})
	if model != "" && cfg.Token != "" {
		models[model] = cfg
	}
	return models
}

func printProxyTokenHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy token")
	fmt.Println("  proxy token --provider MODEL")
	fmt.Println("  proxy token --n N [--start 'YYYY-MM-DD HH:MM:SS'] [--close 'YYYY-MM-DD HH:MM:SS'] [--agentId ID]")
	fmt.Println("  proxy token get [--n N] [--start 'YYYY-MM-DD HH:MM:SS'] [--close 'YYYY-MM-DD HH:MM:SS'] [--agentId ID]")
	fmt.Println("  proxy token --agentId ID --model MODEL --function NAME --total N [--thinking N --input N --cache N --timestamp MS]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --provider MODEL   仅输出指定 provider 对应的 token")
	fmt.Println("  --n N              查询最新 N 条本地 token 用量记录；支持与 --start/--close 组合")
	fmt.Println("  --start TIME       查询开始时间，支持 yyyyMMdd-hhmmss 或 YYYY-MM-DD HH:MM:SS")
	fmt.Println("  --close TIME       查询结束时间，支持 yyyyMMdd-hhmmss 或 YYYY-MM-DD HH:MM:SS，默认当前时间")
	fmt.Println("  --agentId ID       Token 消费所属 AgentId")
	fmt.Println("  --model MODEL      Token 消费对应模型")
	fmt.Println("  --function NAME    Token 消费用途")
	fmt.Println("  --thinking N       thinking token 数")
	fmt.Println("  --input N          input token 数")
	fmt.Println("  --total N          total token 数")
	fmt.Println("  --cache N          cache token 数")
	fmt.Println("  --timestamp MS     记录时间戳（毫秒），不传默认当前时间")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy token")
	fmt.Println("  proxy token --provider deepseek")
	fmt.Println("  proxy token --n 500")
	fmt.Println("  proxy token get --n 500 --start '2026-06-14 12:00:00' --close '2026-06-14 14:00:00'")
	fmt.Println("  proxy token --agentId demo-agent --model deepseek-chat --function cli/get --thinking 10 --input 20 --total 30 --cache 5")
}

func printProxyTokenGetHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy token get [--n N] [--start 'YYYY-MM-DD HH:MM:SS'] [--close 'YYYY-MM-DD HH:MM:SS'] [--agentId ID]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --n N            查询最新 N 条本地 token 用量记录，默认 500")
	fmt.Println("  --start TIME     查询开始时间，支持 yyyyMMdd-hhmmss 或 YYYY-MM-DD HH:MM:SS")
	fmt.Println("  --close TIME     查询结束时间，支持 yyyyMMdd-hhmmss 或 YYYY-MM-DD HH:MM:SS，默认当前时间")
	fmt.Println("  --agentId ID     仅查询指定 AgentId 的 token 用量")
	fmt.Println("  --agent ID       AgentId 别名")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy token get --n 500")
	fmt.Println("  proxy token get --n 500 --start '2026-06-14 12:00:00' --close '2026-06-14 14:00:00'")
}

func writeProxyTokenCLIOutput(w io.Writer, models map[string]tokenConfig, provider string) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)

	provider = sharedutil.NormalizeTokenModelName(provider)
	if provider != "" {
		single := map[string]tokenConfig{}
		if cfg, ok := models[provider]; ok {
			single[provider] = cfg
		}
		return encoder.Encode(single)
	}

	keys := make([]string, 0, len(models))
	for key := range models {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	items := make([]map[string]tokenConfig, 0, len(keys))
	for _, key := range keys {
		items = append(items, map[string]tokenConfig{key: models[key]})
	}
	return encoder.Encode(items)
}

func writeProxyTokenConsumeCLIOutput(w io.Writer, result tokenconsume.QueryResult) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(map[string]interface{}{
		"status":  0,
		"details": result.Details,
		"summary": result.Summary,
	})
}

func resolveProxyTokenQueryRange(startRaw, closeRaw string) (int64, int64, error) {
	startTimestamp := int64(0)
	closeTimestamp := time.Now().UnixMilli()
	var err error
	if strings.TrimSpace(startRaw) != "" {
		startTimestamp, err = tokenconsume.ParseFlexibleQueryTime(startRaw, time.Local)
		if err != nil {
			return 0, 0, err
		}
	}
	if strings.TrimSpace(closeRaw) != "" {
		closeTimestamp, err = tokenconsume.ParseFlexibleQueryTime(closeRaw, time.Local)
		if err != nil {
			return 0, 0, err
		}
	}
	if closeTimestamp < startTimestamp {
		return 0, 0, fmt.Errorf("closeTime must be greater than or equal to starTime")
	}
	return startTimestamp, closeTimestamp, nil
}

func runProxyTokenConsumeQuery(db *sql.DB, agentID, startRaw, closeRaw string, limit int) {
	if limit <= 0 {
		log.Fatal("n must be a positive integer")
	}
	startTimestamp, closeTimestamp, err := resolveProxyTokenQueryRange(startRaw, closeRaw)
	if err != nil {
		log.Fatal(err)
	}
	result, err := tokenconsume.QueryLatestRange(db, agentID, startTimestamp, closeTimestamp, limit)
	if err != nil {
		log.Fatal(err)
	}
	if err := writeProxyTokenConsumeCLIOutput(os.Stdout, result); err != nil {
		log.Fatal(err)
	}
}

func runProxyTokenGetCLI(args []string) {
	if hasHelpFlag(args) {
		printProxyTokenGetHelp()
		return
	}
	fs := flag.NewFlagSet("token get", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	limit := fs.Int("n", 500, "query latest N consume records")
	startRaw := fs.String("start", "", "consume query start time")
	closeRaw := fs.String("close", "", "consume query close time")
	agentID := fs.String("agentId", "", "consume agent id")
	agent := fs.String("agent", "", "consume agent id (deprecated)")
	if err := fs.Parse(args); err != nil {
		log.Fatal(err)
	}
	if fs.NArg() != 0 {
		log.Fatalf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}
	targetAgentID := strings.TrimSpace(*agentID)
	if targetAgentID == "" {
		targetAgentID = strings.TrimSpace(*agent)
	}
	runProxyTokenConsumeQuery(db, targetAgentID, *startRaw, *closeRaw, *limit)
}

func runProxyTokenCLI(args []string) {
	if len(args) > 0 && strings.EqualFold(strings.TrimSpace(args[0]), "get") {
		runProxyTokenGetCLI(args[1:])
		return
	}
	if hasHelpFlag(args) {
		printProxyTokenHelp()
		return
	}

	fs := flag.NewFlagSet("token", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	provider := fs.String("provider", "", "provider name")
	name := fs.String("name", "", "provider name (deprecated)")
	queryLimit := fs.Int("n", 0, "query latest N consume records")
	startRaw := fs.String("start", "", "consume query start time")
	closeRaw := fs.String("close", "", "consume query close time")
	recordMode := fs.Bool("record", false, "record token consume entry")
	thinking := fs.Int("thinking", 0, "thinking token count")
	inputTokens := fs.Int("input", 0, "input token count")
	totalTokens := fs.Int("total", 0, "total token count")
	cacheTokens := fs.Int("cache", 0, "cache token count")
	model := fs.String("model", "", "consume model")
	agentID := fs.String("agentId", "", "consume agent id")
	agent := fs.String("agent", "", "consume agent id (deprecated)")
	functionName := fs.String("function", "", "consume usage")
	timestamp := fs.Int64("timestamp", 0, "consume timestamp in unix milliseconds")
	if err := fs.Parse(args); err != nil {
		log.Fatal(err)
	}
	if fs.NArg() != 0 {
		log.Fatalf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}

	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}
	targetAgentID := strings.TrimSpace(*agentID)
	if targetAgentID == "" {
		targetAgentID = strings.TrimSpace(*agent)
	}
	queryMode := *queryLimit > 0 || strings.TrimSpace(*startRaw) != "" || strings.TrimSpace(*closeRaw) != ""
	if queryMode {
		selectedProvider := strings.TrimSpace(*provider)
		if selectedProvider == "" {
			selectedProvider = strings.TrimSpace(*name)
		}
		if selectedProvider != "" {
			log.Fatal("provider filter is not supported in token consume query mode")
		}
		if *recordMode || strings.TrimSpace(*model) != "" || strings.TrimSpace(*functionName) != "" || *thinking != 0 || *inputTokens != 0 || *totalTokens != 0 || *cacheTokens != 0 || *timestamp != 0 {
			log.Fatal("token consume query flags cannot be combined with record flags")
		}
		limit := *queryLimit
		if limit == 0 {
			limit = 500
		}
		runProxyTokenConsumeQuery(db, targetAgentID, *startRaw, *closeRaw, limit)
		return
	}
	consumeWriteMode := *recordMode ||
		targetAgentID != "" ||
		strings.TrimSpace(*model) != "" ||
		strings.TrimSpace(*functionName) != "" ||
		*thinking != 0 ||
		*inputTokens != 0 ||
		*totalTokens != 0 ||
		*cacheTokens != 0 ||
		*timestamp != 0
	if consumeWriteMode {
		record, err := tokenconsume.Insert(db, tokenconsume.Record{
			Thinking:  *thinking,
			Input:     *inputTokens,
			Total:     *totalTokens,
			Cache:     *cacheTokens,
			Model:     strings.TrimSpace(*model),
			AgentID:   targetAgentID,
			Function:  strings.TrimSpace(*functionName),
			Timestamp: *timestamp,
		})
		if err != nil {
			log.Fatal(err)
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(map[string]interface{}{"status": 0, "record": record}); err != nil {
			log.Fatal(err)
		}
		return
	}
	models, _, err := readTokenStore(db)
	if err != nil {
		log.Fatal(err)
	}
	selectedProvider := strings.TrimSpace(*provider)
	if selectedProvider == "" {
		selectedProvider = strings.TrimSpace(*name)
	}
	if err := writeProxyTokenCLIOutput(os.Stdout, models, selectedProvider); err != nil {
		log.Fatal(err)
	}
}

func printProxySandboxHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy sandbox --chatId ID")
	fmt.Println("  proxy sandbox --agentId ID --chatId ID --sandbox off|filepick|net|filepick_net [--dir DIR]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --agentId ID      当前会话所属 AgentId；查询可省略，写入必填")
	fmt.Println("  --chatId ID       当前会话所属 ChatId")
	fmt.Println("  --chat ID         ChatId 别名")
	fmt.Println("  --sandbox MODE    写入当前会话沙盒模式；off 表示关闭，不传则只查询")
	fmt.Println("  --dir DIR         filepick/filepick_net 手动指定白名单目录，不弹窗")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy sandbox --chatId chat-001")
	fmt.Println("  proxy sandbox --agentId A --chatId chat-001 --sandbox filepick_net")
	fmt.Println("  proxy sandbox --agentId A --chatId chat-001 --sandbox filepick --dir /Users/me/Desktop")
	fmt.Println("  proxy sandbox --agentId A --chatId chat-001 --sandbox off")
}

func runProxySandboxCLI(args []string) {
	if hasHelpFlag(args) {
		printProxySandboxHelp()
		return
	}

	fs := flag.NewFlagSet("proxy sandbox", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	agentID := fs.String("agentId", "", "agent id")
	chatID := fs.String("chatId", "", "chat id")
	chatAlias := fs.String("chat", "", "chat id")
	sandboxRaw := fs.String("sandbox", "", "sandbox mode")
	allowedDir := fs.String("dir", "", "manual whitelist directory for filepick modes")
	if err := fs.Parse(args); err != nil {
		log.Fatal(err)
	}
	if fs.NArg() != 0 {
		log.Fatalf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}

	targetAgentID := strings.TrimSpace(*agentID)
	targetChatID := strings.TrimSpace(*chatID)
	if targetChatID == "" {
		targetChatID = strings.TrimSpace(*chatAlias)
	}
	if targetChatID == "" {
		log.Fatal("chatId is required")
	}

	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}

	var (
		state    sandboxstate.State
		recorded bool
	)
	if strings.TrimSpace(*sandboxRaw) != "" {
		if targetAgentID == "" {
			log.Fatal("agentId is required when setting sandbox")
		}
		mode, err := parseSandboxUpdateValue(*sandboxRaw)
		if err != nil {
			log.Fatal(err)
		}
		resolvedAllowedDir, err := proxyPrimeSandboxDirectoryFn(mode, *allowedDir)
		if err != nil {
			log.Fatal(err)
		}
		previous, existed, err := sandboxstate.Get(db, "", targetChatID)
		if err != nil {
			log.Fatal(err)
		}
		beforeMode := ""
		if existed {
			beforeMode = previous.Sandbox
		}
		state, err = sandboxstate.SetWithDirectory(db, targetAgentID, targetChatID, mode, resolvedAllowedDir)
		if err != nil {
			log.Fatal(err)
		}
		logProxySandboxChange(targetAgentID, targetChatID, beforeMode, state.Sandbox)
		recorded = strings.TrimSpace(state.Sandbox) != ""
	} else {
		if strings.TrimSpace(*allowedDir) != "" {
			log.Fatal("--dir requires --sandbox filepick or --sandbox filepick_net")
		}
		var err error
		state, recorded, err = sandboxstate.Get(db, targetAgentID, targetChatID)
		if err != nil {
			log.Fatal(err)
		}
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(map[string]interface{}{
		"status":     0,
		"agentId":    state.AgentID,
		"chatId":     state.ChatID,
		"sandbox":    state.Sandbox,
		"allowedDir": state.AllowedDir,
		"recorded":   recorded,
		"updatedAt":  state.UpdatedAt,
	}); err != nil {
		log.Fatal(err)
	}
}

func (p *ProxyServer) HandleConsume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	if r.Method == http.MethodDelete {
		deleted, err := tokenconsume.Clear(db)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "clear error: " + err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "deleted": deleted})
		return
	}
	startRaw := strings.TrimSpace(r.URL.Query().Get("starTime"))
	if startRaw == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "starTime is required"})
		return
	}
	startTimestamp, err := tokenconsume.ParseQueryTime(startRaw, time.Local)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "starTime must use format yyyyMMdd-hhmmss"})
		return
	}
	closeRaw := strings.TrimSpace(r.URL.Query().Get("closeTime"))
	if closeRaw == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "closeTime is required"})
		return
	}
	closeTimestamp, err := tokenconsume.ParseQueryTime(closeRaw, time.Local)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "closeTime must use format yyyyMMdd-hhmmss"})
		return
	}
	limit := 500
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil || parsed <= 0 {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "limit must be a positive integer"})
			return
		}
		limit = parsed
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind != "" && kind != "model" && kind != "voice" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "kind must be model or voice"})
		return
	}
	agentID := r.URL.Query().Get("agentId")
	result, err := tokenconsume.QueryLatestRangeByKind(db, agentID, startTimestamp, closeTimestamp, limit, kind)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
		return
	}
	voiceAvailable, err := tokenconsume.HasVoiceRecords(db, agentID, startTimestamp, closeTimestamp)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query voice usage error: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "details": result.Details, "summary": result.Summary, "voiceAvailable": voiceAvailable})
}

func proxySandboxTarget(r *http.Request) (string, string, error) {
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	chatID := strings.TrimSpace(r.URL.Query().Get("chatId"))
	if chatID == "" {
		chatID = strings.TrimSpace(r.URL.Query().Get("chat"))
	}
	if chatID == "" {
		return "", "", fmt.Errorf("chatId is required")
	}
	return agentID, chatID, nil
}

func parseSandboxUpdateValue(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "off", "disable", "disabled", "none", "close", "closed":
		return "", nil
	case sandboxstate.ModeFilePick, sandboxstate.ModeNet, sandboxstate.ModeFilePickNet:
		return sandboxstate.NormalizeMode(value), nil
	default:
		return "", fmt.Errorf("sandbox must be one of off,filepick,net,filepick_net")
	}
}

func proxySandboxModeFromRequestPath(r *http.Request) (string, bool, error) {
	if r == nil || r.URL == nil {
		return "", false, fmt.Errorf("sandbox request is invalid")
	}
	path := strings.TrimSpace(r.URL.Path)
	switch {
	case path == "/api/sandbox=off":
		return "", true, nil
	case strings.HasPrefix(path, "/api/sandbox="):
		mode, err := parseSandboxUpdateValue(strings.TrimPrefix(path, "/api/sandbox="))
		if err != nil {
			return "", false, err
		}
		return mode, true, nil
	case path == "/api/sandbox":
		return "", false, nil
	default:
		return "", false, fmt.Errorf("unsupported sandbox path: %s", path)
	}
}

func writeProxySandboxState(w http.ResponseWriter, state sandboxstate.State, recorded bool) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":     0,
		"agentId":    state.AgentID,
		"chatId":     state.ChatID,
		"sandbox":    state.Sandbox,
		"allowedDir": state.AllowedDir,
		"recorded":   recorded,
		"updatedAt":  state.UpdatedAt,
	})
}

func (p *ProxyServer) handleSandboxQuery(w http.ResponseWriter, r *http.Request, allowSet bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}

	agentID, chatID, err := proxySandboxTarget(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}

	if allowSet {
		if agentID == "" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agentId is required"})
			return
		}
		mode, shouldSet, err := proxySandboxModeFromRequestPath(r)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
			return
		}
		if !shouldSet {
			if strings.TrimSpace(r.URL.Query().Get("dir")) != "" {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "dir requires sandbox mode filepick or filepick_net"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "sandbox mode is required"})
			return
		}
		previous, recorded, err := sandboxstate.Get(db, "", chatID)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
			return
		}
		beforeMode := ""
		if recorded {
			beforeMode = previous.Sandbox
		}
		allowedDir, err := proxyPrimeSandboxDirectoryFn(mode, r.URL.Query().Get("dir"))
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
			return
		}
		state, err := sandboxstate.SetWithDirectory(db, agentID, chatID, mode, allowedDir)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "save error: " + err.Error()})
			return
		}
		logProxySandboxChange(agentID, chatID, beforeMode, state.Sandbox)
		writeProxySandboxState(w, state, strings.TrimSpace(state.Sandbox) != "")
		return
	}

	state, found, err := sandboxstate.Get(db, agentID, chatID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
		return
	}
	writeProxySandboxState(w, state, found)
}

func (p *ProxyServer) HandleSandbox(w http.ResponseWriter, r *http.Request) {
	p.handleSandboxQuery(w, r, true)
}

func (p *ProxyServer) HandleSandboxStatus(w http.ResponseWriter, r *http.Request) {
	p.handleSandboxQuery(w, r, false)
}

func validateRegisteredModel(db *sql.DB, model string) error {
	model = sharedutil.NormalizeTokenModelName(model)
	if model == "" {
		return fmt.Errorf("model is required")
	}
	models, _, err := readTokenStore(db)
	if err != nil {
		return fmt.Errorf("query token failed: %w", err)
	}
	cfg, ok := models[model]
	if !ok {
		return fmt.Errorf("model not registered: %s", model)
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return fmt.Errorf("model token is empty: %s", model)
	}
	return nil
}

func lookupTokenConfigByModel(db *sql.DB, model string) (tokenConfig, error) {
	model = sharedutil.NormalizeTokenModelName(model)
	if model == "" {
		return tokenConfig{}, nil
	}
	models, _, err := readTokenStore(db)
	if err != nil {
		return tokenConfig{}, err
	}
	return normalizeTokenConfig(models[model]), nil
}

func injectConfiguredModelMetadata(metaMap map[string]interface{}, cfg tokenConfig) {
	if metaMap == nil {
		return
	}
	if cfg.BaseURL != "" {
		metaMap["__url"] = cfg.BaseURL
	}
	if cfg.ModelBase != "" {
		metaMap["__model"] = cfg.ModelBase
	}
	if cfg.ModelFast != "" {
		metaMap["__model_fast"] = cfg.ModelFast
	}
	if cfg.ModelThinking != "" {
		metaMap["__model_thinking"] = cfg.ModelThinking
	}
	if cfg.ModelMultiInput != "" {
		metaMap["__model_multi_input"] = cfg.ModelMultiInput
	}
	if cfg.ModelMultiOutput != "" {
		metaMap["__model_multi_output"] = cfg.ModelMultiOutput
	}
}

func writeTokenStore(db *sql.DB, models map[string]string) error {
	configs := make(map[string]tokenConfig, len(models))
	for model, token := range models {
		configs[model] = tokenConfig{Token: token}
	}
	return writeTokenStoreConfigs(db, configs)
}

func writeTokenStoreConfigs(db *sql.DB, models map[string]tokenConfig) error {
	return writeTokenStoreChanges(db, models, nil)
}

type tokenStoreVariant struct {
	Model string
	Token string
}

func listCanonicalTokenStoreVariants(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, canonical string) ([]tokenStoreVariant, error) {
	canonical = sharedutil.NormalizeTokenModelName(canonical)
	if canonical == "" {
		return nil, nil
	}
	rows, err := q.Query(`SELECT model, token FROM token_store`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	variants := make([]tokenStoreVariant, 0, 1)
	for rows.Next() {
		var stored tokenStoreVariant
		if err := rows.Scan(&stored.Model, &stored.Token); err != nil {
			return nil, err
		}
		if sharedutil.NormalizeTokenModelName(stored.Model) == canonical {
			variants = append(variants, stored)
		}
	}
	return variants, rows.Err()
}

func writeTokenStoreChanges(db *sql.DB, models map[string]tokenConfig, removedModels []string) error {
	if err := ensureTokenStore(db); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	upsertStmt, err := tx.Prepare(`INSERT INTO token_store (model, token, __url, __model, __model_fast, __model_thinking, __model_multi_input, __model_multi_output, __custom_cleared, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(model) DO UPDATE SET token=excluded.token, __url=excluded.__url, __model=excluded.__model, __model_fast=excluded.__model_fast, __model_thinking=excluded.__model_thinking, __model_multi_input=excluded.__model_multi_input, __model_multi_output=excluded.__model_multi_output, __custom_cleared=excluded.__custom_cleared, updated_at=excluded.updated_at`)
	if err != nil {
		return err
	}
	defer upsertStmt.Close()

	deleteStmt, err := tx.Prepare(`DELETE FROM token_store WHERE model = ?`)
	if err != nil {
		return err
	}
	defer deleteStmt.Close()

	logStmt, err := tx.Prepare(`INSERT INTO proxy_agent_provider_log (agent_id, chat_id, model, token, action, updated_at) VALUES (?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer logStmt.Close()

	now := time.Now().Format(time.RFC3339)
	for _, removedModel := range removedModels {
		model := sharedutil.NormalizeTokenModelName(removedModel)
		if model == "" {
			continue
		}
		if _, keep := models[model]; keep {
			continue
		}
		variants, err := listCanonicalTokenStoreVariants(tx, model)
		if err != nil {
			return err
		}
		for _, variant := range variants {
			if _, err := deleteStmt.Exec(variant.Model); err != nil {
				return err
			}
			if _, err := logStmt.Exec("", "", variant.Model, variant.Token, "delete", now); err != nil {
				return err
			}
		}
	}

	for model, cfg := range models {
		model = sharedutil.NormalizeTokenModelName(model)
		cfg = normalizeTokenConfig(cfg)
		if model == "" || cfg.Token == "" {
			continue
		}

		action := "insert"
		variants, err := listCanonicalTokenStoreVariants(tx, model)
		if err != nil {
			return err
		}
		for _, variant := range variants {
			if variant.Model == model {
				action = "update"
				continue
			}
			if _, err := deleteStmt.Exec(variant.Model); err != nil {
				return err
			}
			if _, err := logStmt.Exec("", "", variant.Model, variant.Token, "delete", now); err != nil {
				return err
			}
		}

		if _, err := upsertStmt.Exec(model, cfg.Token, cfg.BaseURL, cfg.ModelBase, cfg.ModelFast, cfg.ModelThinking, cfg.ModelMultiInput, cfg.ModelMultiOutput, cfg.CustomCleared, now); err != nil {
			return err
		}
		if _, err := logStmt.Exec("", "", model, cfg.Token, action, now); err != nil {
			return err
		}
	}
	if err := clearRemovedMultimodalProviderReferences(tx, removedModels); err != nil {
		return err
	}
	return tx.Commit()
}

func normalizeRemovedTokenModels(payload tokenPayload, models map[string]tokenConfig) []string {
	if len(payload.RemovedModels) == 0 {
		return nil
	}
	removed := make([]string, 0, len(payload.RemovedModels))
	seen := make(map[string]struct{}, len(payload.RemovedModels))
	for _, raw := range payload.RemovedModels {
		model := sharedutil.NormalizeTokenModelName(raw)
		if model == "" {
			continue
		}
		if _, keep := models[model]; keep {
			continue
		}
		if _, exists := seen[model]; exists {
			continue
		}
		seen[model] = struct{}{}
		removed = append(removed, model)
	}
	return removed
}

func multimodalProviderReference(value string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "@") {
		return ""
	}
	return sharedutil.NormalizeTokenModelName(strings.TrimSpace(strings.TrimPrefix(value, "@")))
}

func clearRemovedMultimodalProviderReferences(tx *sql.Tx, removedModels []string) error {
	removed := make(map[string]struct{}, len(removedModels))
	for _, model := range removedModels {
		model = sharedutil.NormalizeTokenModelName(model)
		if model != "" {
			removed[model] = struct{}{}
		}
	}
	if len(removed) == 0 {
		return nil
	}
	now := time.Now().Format(time.RFC3339)

	rows, err := tx.Query(`SELECT model, __model_multi_input, __model_multi_output FROM token_store`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type referenceUpdate struct {
		model            string
		clearMultiInput  bool
		clearMultiOutput bool
	}
	updates := make([]referenceUpdate, 0)
	for rows.Next() {
		var model, multiInput, multiOutput string
		if err := rows.Scan(&model, &multiInput, &multiOutput); err != nil {
			return err
		}
		_, clearMultiInput := removed[multimodalProviderReference(multiInput)]
		_, clearMultiOutput := removed[multimodalProviderReference(multiOutput)]
		if clearMultiInput || clearMultiOutput {
			updates = append(updates, referenceUpdate{model: model, clearMultiInput: clearMultiInput, clearMultiOutput: clearMultiOutput})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, update := range updates {
		if update.clearMultiInput && update.clearMultiOutput {
			if _, err := tx.Exec(`UPDATE token_store SET __model_multi_input = '', __model_multi_output = '', updated_at = ? WHERE model = ?`, now, update.model); err != nil {
				return err
			}
			continue
		}
		if update.clearMultiInput {
			if _, err := tx.Exec(`UPDATE token_store SET __model_multi_input = '', updated_at = ? WHERE model = ?`, now, update.model); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`UPDATE token_store SET __model_multi_output = '', updated_at = ? WHERE model = ?`, now, update.model); err != nil {
			return err
		}
	}
	return nil
}

func deleteTokenStoreModel(db *sql.DB, model string) error {
	if err := ensureTokenStore(db); err != nil {
		return err
	}
	model = sharedutil.NormalizeTokenModelName(model)
	if model == "" {
		return fmt.Errorf("model is required")
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	variants, err := listCanonicalTokenStoreVariants(tx, model)
	if err != nil {
		return err
	}
	now := time.Now().Format(time.RFC3339)
	for _, variant := range variants {
		if _, err := tx.Exec(`DELETE FROM token_store WHERE model = ?`, variant.Model); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO proxy_agent_provider_log (agent_id, chat_id, model, token, action, updated_at) VALUES (?,?,?,?,?,?)`, "", "", variant.Model, variant.Token, "delete", now); err != nil {
			return err
		}
	}
	if err := clearRemovedMultimodalProviderReferences(tx, []string{model}); err != nil {
		return err
	}
	return tx.Commit()
}

// HandleSwarm serves POST /api/config?agentId=xxx, creating or updating config.json.
func (p *ProxyServer) HandleSwarm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "read body failed"})
		return
	}

	var actionPayload configActionPayload
	if err := json.Unmarshal(body, &actionPayload); err == nil {
		if strings.EqualFold(strings.TrimSpace(actionPayload.Action), "delete_model") {
			db, err := getDataDB()
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
				return
			}
			if err := deleteTokenStoreModel(db, actionPayload.Model); err != nil {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "delete model failed: " + err.Error()})
				return
			}
			models, updatedAt, err := readTokenStore(db)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"status":    0,
				"action":    "delete_model",
				"model":     sharedutil.NormalizeTokenModelName(actionPayload.Model),
				"models":    models,
				"updatedAt": updatedAt,
			})
			return
		}
	}

	agentID := r.URL.Query().Get("agentId")
	if agentID == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agentId is required"})
		return
	}
	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent metadata error: " + err.Error()})
		return
	}
	var workspace string
	for _, a := range metadata.Agents {
		if a.AgentID == agentID {
			workspace = a.Workspace
			break
		}
	}
	if workspace == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agent not found: " + agentID})
		return
	}
	var sc AgentConfig
	if err := json.Unmarshal(body, &sc); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "invalid JSON"})
		return
	}
	if len([]rune(sc.Description)) > 200 {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "description exceeds 200 characters"})
		return
	}
	if err := agentcore.UpdateAgentConfig(workspace, body); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "write failed: " + err.Error()})
		return
	}
	flushAgentCache()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "agentId": agentID})
}

func (p *ProxyServer) HandleToken(w http.ResponseWriter, r *http.Request) {
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}

	switch r.Method {
	case http.MethodGet:
		models, updatedAt, err := readTokenStore(db)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "models": models, "updatedAt": updatedAt})
	case http.MethodPost:
		var payload tokenPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "invalid request: " + err.Error()})
			return
		}
		models := normalizeTokenPayload(payload)
		removedModels := normalizeRemovedTokenModels(payload, models)
		if err := writeTokenStoreChanges(db, models, removedModels); err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "save error: " + err.Error()})
			return
		}
		updatedModels, updatedAt, err := readTokenStore(db)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "models": updatedModels, "updatedAt": updatedAt})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandleDownload serves GET /api/download?path=xxx, downloading a file or directory (as zip).
func (p *ProxyServer) HandleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pathParam := r.URL.Query().Get("path")
	if pathParam == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	resolved, err := ResolveCaseInsensitive(pathParam)
	if err != nil {
		http.Error(w, "文件不存在: "+err.Error(), http.StatusNotFound)
		return
	}
	info, err := os.Stat(resolved)
	if err != nil {
		http.Error(w, "无法访问: "+err.Error(), http.StatusNotFound)
		return
	}
	if info.IsDir() {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(resolved)+`.zip"`)
		zw := zip.NewWriter(w)
		defer zw.Close()
		filepath.WalkDir(resolved, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(resolved, path)
			if d.IsDir() {
				if rel != "." {
					zw.Create(rel + "/")
				}
				return nil
			}
			fw, err := zw.Create(rel)
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			io.Copy(fw, f)
			return nil
		})
		return
	}
	// Single file: stream download
	f, err := os.Open(resolved)
	if err != nil {
		http.Error(w, "读取失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(resolved)+`"`)
	http.ServeContent(w, r, filepath.Base(resolved), info.ModTime(), f)
}

// HandleProfileParitySettings serves the global app-level memory preference.
func (p *ProxyServer) HandleProfileParitySettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		enabled, err := readProxyProfileParitySetting()
		if err != nil {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "read profile parity setting failed: " + err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "enabled": enabled})
	case http.MethodPost:
		var request struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Enabled == nil {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "enabled must be a boolean"})
			return
		}
		if err := writeProxyProfileParitySetting(*request.Enabled); err != nil {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "save profile parity setting failed: " + err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "enabled": *request.Enabled})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// HandleCron serves POST /api/cron/create?agentId=xxx, creating a cron task.
func (p *ProxyServer) HandleCron(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := r.URL.Query().Get("agentId")
	if agentID == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agentId is required"})
		return
	}

	var req cronCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "invalid request: " + err.Error()})
		return
	}
	if err := validateProxyAgentExists(p.AgentDir, p.currentDeviceID(), agentID); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	resp, err := createCronTask(agentID, req)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

type cronMetaFilter struct {
	AgentID       string
	ChatID        string
	TaskType      string
	Model         string
	Content       string
	Cycle         *int
	Status        *int
	RecurringOnly bool
	StartFrom     *time.Time
	StartTo       *time.Time
}

type cronDetailFilter struct {
	MetaID   *int
	AgentID  string
	ChatID   string
	TaskType string
	Model    string
	Content  string
	Cycle    *int
	Status   *int
	ExecFrom *time.Time
	ExecTo   *time.Time
}

type cronMetaResult struct {
	ID                int    `json:"id"`
	Cycle             int    `json:"cycle"`
	RawTime           string `json:"rawTime"`
	AgentID           string `json:"agentId"`
	Type              string `json:"type"`
	Model             string `json:"model"`
	Thinking          bool   `json:"thinking"`
	ReasoningEffort   string `json:"reasoning_effort"`
	CapabilityEnabled bool   `json:"capability_enabled"`
	CapabilityLevel   string `json:"capability_level"`
	Verify            bool   `json:"verify"`
	RouterDisable     bool   `json:"router_disable"`
	Cron              string `json:"cron"`
	Content           string `json:"content"`
	ResponseSchema    string `json:"responseSchema"`
	ChatID            string `json:"chatId,omitempty"`
	DetailStatuses    string `json:"detailStatuses,omitempty"`
}

type cronDetailResult struct {
	ID                int    `json:"id"`
	MetaID            int    `json:"metaId"`
	ExecTime          int64  `json:"execTime"`
	AgentID           string `json:"agentId"`
	ChatID            string `json:"chatId,omitempty"`
	MetaRef           string `json:"metaRef,omitempty"`
	Type              string `json:"type"`
	Model             string `json:"model"`
	Thinking          bool   `json:"thinking"`
	ReasoningEffort   string `json:"reasoning_effort"`
	CapabilityEnabled bool   `json:"capability_enabled"`
	CapabilityLevel   string `json:"capability_level"`
	Verify            bool   `json:"verify"`
	RouterDisable     bool   `json:"router_disable"`
	Content           string `json:"content"`
	ResponseSchema    string `json:"responseSchema"`
	ResultContent     string `json:"resultContent,omitempty"`
	RepliedAt         string `json:"repliedAt,omitempty"`
	Started           int    `json:"started"`
	Cycle             int    `json:"cycle"`
	RawTime           string `json:"rawTime"`
	Cron              string `json:"cron"`
}

type cronMetaLogEntry struct {
	MetaID            int
	AgentID           string
	ChatID            string
	TaskType          string
	Action            string
	Cycle             int
	RawTime           string
	Model             string
	Thinking          bool
	ReasoningEffort   string
	CapabilityEnabled bool
	CapabilityLevel   string
	Verify            bool
	RouterDisable     bool
	Cron              string
	Content           string
	ResponseSchema    string
	CreatedAt         string
}

type cronDetailLogEntry struct {
	DetailID          int
	MetaID            int
	AgentID           string
	ChatID            string
	TaskType          string
	Action            string
	ExecTime          int64
	Model             string
	Thinking          bool
	CapabilityEnabled bool
	CapabilityLevel   string
	Verify            bool
	RouterDisable     bool
	Content           string
	ResponseSchema    string
	Started           int
	OccurredAt        string
}

type cronQueryOptions struct {
	MetaID         string
	DetailID       string
	ID             string
	AgentID        string
	ChatID         string
	TaskType       string
	Model          string
	Content        string
	Cycle          *int
	Time           string
	Date           string
	From           string
	To             string
	IncludeHistory bool
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func parseOptionalIntValue(value string) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("invalid integer value: %s", value)
	}
	return &parsed, nil
}

func parseCronStatusFilter(value string) (*int, error) {
	status, err := parseOptionalIntValue(value)
	if err != nil || status == nil {
		return status, err
	}
	if *status < 0 || *status > 3 {
		return nil, fmt.Errorf("status must be one of 0,1,2,3")
	}
	return status, nil
}

func parseCronMetaIDValue(value string) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	lower := strings.ToLower(value)
	for _, prefix := range []string{"cron_", "meta_"} {
		if strings.HasPrefix(lower, prefix) {
			value = value[len(prefix):]
			break
		}
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("invalid metaId: %s", value)
	}
	return &parsed, nil
}

func parseCronDetailIDValue(value string) (*int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "detail_") {
		value = value[7:]
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("invalid detailId: %s", value)
	}
	return &parsed, nil
}

func parseFlexibleLocalTime(value string) (time.Time, bool, error) {
	value = strings.TrimSpace(value)
	layouts := []struct {
		layout   string
		dateOnly bool
		rfc3339  bool
	}{
		{layout: "2006-01-02 15:04:05"},
		{layout: "2006-01-02 15:04"},
		{layout: "2006-01-02T15:04:05"},
		{layout: "2006-01-02T15:04"},
		{layout: time.RFC3339, rfc3339: true},
		{layout: "2006-01-02", dateOnly: true},
	}
	for _, item := range layouts {
		var (
			t   time.Time
			err error
		)
		if item.rfc3339 {
			t, err = time.Parse(item.layout, value)
			if err == nil {
				return t.In(time.Local), item.dateOnly, nil
			}
			continue
		}
		t, err = time.ParseInLocation(item.layout, value, time.Local)
		if err == nil {
			return t, item.dateOnly, nil
		}
	}
	return time.Time{}, false, fmt.Errorf("invalid time format: %s", value)
}

func resolveTimeRange(exactValue, dateValue, fromValue, toValue string, defaultFuture bool) (*time.Time, *time.Time, error) {
	if exact := firstNonEmpty(exactValue, dateValue); exact != "" {
		t, dateOnly, err := parseFlexibleLocalTime(exact)
		if err != nil {
			return nil, nil, err
		}
		if dateOnly {
			start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
			end := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local)
			return &start, &end, nil
		}
		return &t, &t, nil
	}

	var (
		from *time.Time
		to   *time.Time
	)
	if strings.TrimSpace(fromValue) != "" {
		t, dateOnly, err := parseFlexibleLocalTime(fromValue)
		if err != nil {
			return nil, nil, err
		}
		if dateOnly {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
		}
		from = &t
	}
	if strings.TrimSpace(toValue) != "" {
		t, dateOnly, err := parseFlexibleLocalTime(toValue)
		if err != nil {
			return nil, nil, err
		}
		if dateOnly {
			t = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local)
		}
		to = &t
	}
	if from == nil && to == nil && defaultFuture {
		now := time.Now()
		from = &now
	}
	return from, to, nil
}

func parseCronQueryArgs(args []string) (cronQueryOptions, error) {
	var opts cronQueryOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			continue
		}
		key := strings.TrimPrefix(arg, "--")
		value := ""
		hasValue := false
		if parts := strings.SplitN(key, "=", 2); len(parts) == 2 {
			key = parts[0]
			value = parts[1]
			hasValue = true
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			value = args[i+1]
			hasValue = true
			i++
		}

		switch key {
		case "id":
			if hasValue {
				opts.ID = value
			}
		case "meta", "metaId", "meta-id":
			if hasValue {
				opts.MetaID = value
			}
		case "detail", "detailId", "detail-id":
			if hasValue {
				opts.DetailID = value
			}
		case "agent", "agentId":
			if hasValue {
				opts.AgentID = value
			}
		case "chat", "chatId":
			if hasValue {
				opts.ChatID = value
			}
		case "type":
			if hasValue {
				opts.TaskType = value
			}
		case "model":
			if hasValue {
				opts.Model = value
			}
		case "content":
			if hasValue {
				opts.Content = value
			}
		case "cycle":
			if !hasValue {
				return opts, fmt.Errorf("cycle requires a value")
			}
			parsed, err := strconv.Atoi(value)
			if err != nil {
				return opts, fmt.Errorf("invalid cycle: %s", value)
			}
			opts.Cycle = &parsed
		case "time", "rawTime", "raw-time", "start", "startTime", "start-time", "execTime", "exec-time":
			if hasValue {
				opts.Time = value
			}
		case "date":
			if hasValue {
				opts.Date = value
			}
		case "from", "startFrom", "start-from", "execFrom", "exec-from":
			if hasValue {
				opts.From = value
			}
		case "to", "startTo", "start-to", "execTo", "exec-to":
			if hasValue {
				opts.To = value
			}
		}
	}
	return opts, nil
}

func deleteCronMetas(db *sql.DB, filter cronMetaFilter, explicitID string) (int64, []int, error) {
	var metaIDs []int
	if strings.TrimSpace(explicitID) != "" {
		metaID, err := parseCronMetaIDValue(explicitID)
		if err != nil {
			return 0, nil, err
		}
		if metaID == nil {
			return 0, nil, fmt.Errorf("id is required")
		}
		metaIDs = append(metaIDs, *metaID)
	} else {
		items, err := queryCronMetas(db, filter)
		if err != nil {
			return 0, nil, err
		}
		for _, item := range items {
			metaIDs = append(metaIDs, item.ID)
		}
	}
	if len(metaIDs) == 0 {
		return 0, []int{}, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()

	metaMap, err := loadCronMetaLogMap(tx, metaIDs)
	if err != nil {
		return 0, nil, err
	}
	detailItems, err := loadCronDetailsByMetaIDs(tx, metaIDs, true)
	if err != nil {
		return 0, nil, err
	}
	for _, metaID := range metaIDs {
		if _, err := tx.Exec(`DELETE FROM task_detail WHERE meta_id = ? AND started != 3`, metaID); err != nil {
			return 0, nil, err
		}
	}
	res, err := tx.Exec(fmt.Sprintf(`DELETE FROM task_meta WHERE id IN (%s)`, placeholders(len(metaIDs))), intsToInterfaces(metaIDs)...)
	if err != nil {
		return 0, nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	for _, detail := range detailItems {
		appendCronDetailLog(db, cronDetailLogEntry{
			DetailID:      detail.ID,
			MetaID:        detail.MetaID,
			AgentID:       detail.AgentID,
			ChatID:        detail.ChatID,
			TaskType:      detail.Type,
			Action:        "delete",
			ExecTime:      detail.ExecTime,
			Model:         detail.Model,
			Thinking:      detail.Thinking,
			RouterDisable: detail.RouterDisable,
			Content:       detail.Content,
			Started:       detail.Started,
			OccurredAt:    cronLogTimestamp(),
		})
	}
	for _, metaID := range metaIDs {
		if item, ok := metaMap[metaID]; ok {
			appendCronMetaLog(db, cronMetaLogEntry{
				MetaID:        item.ID,
				AgentID:       item.AgentID,
				ChatID:        item.ChatID,
				TaskType:      item.Type,
				Action:        "delete",
				Cycle:         item.Cycle,
				RawTime:       item.RawTime,
				Model:         item.Model,
				Thinking:      item.Thinking,
				RouterDisable: item.RouterDisable,
				Cron:          item.Cron,
				Content:       item.Content,
				CreatedAt:     cronLogTimestamp(),
			})
		}
	}
	return affected, metaIDs, nil
}

func deleteCronDetails(db *sql.DB, filter cronDetailFilter, explicitDetailID, explicitMetaID string) (int64, []int, error) {
	var detailIDs []int
	if strings.TrimSpace(explicitDetailID) != "" {
		detailID, err := parseCronDetailIDValue(explicitDetailID)
		if err != nil {
			return 0, nil, err
		}
		if detailID == nil {
			return 0, []int{}, nil
		}
		detailIDs = append(detailIDs, *detailID)
	} else {
		if strings.TrimSpace(explicitMetaID) != "" {
			metaID, err := parseCronMetaIDValue(explicitMetaID)
			if err != nil {
				return 0, nil, err
			}
			filter.MetaID = metaID
		}
		items, err := queryCronDetails(db, filter)
		if err != nil {
			return 0, nil, err
		}
		for _, item := range items {
			detailIDs = append(detailIDs, item.ID)
		}
	}
	if len(detailIDs) == 0 {
		return 0, []int{}, nil
	}

	detailMap, err := loadCronDetailLogMap(db, detailIDs)
	if err != nil {
		return 0, nil, err
	}
	res, err := db.Exec(fmt.Sprintf(`DELETE FROM task_detail WHERE id IN (%s)`, placeholders(len(detailIDs))), intsToInterfaces(detailIDs)...)
	if err != nil {
		return 0, nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, nil, err
	}
	for _, detailID := range detailIDs {
		if item, ok := detailMap[detailID]; ok {
			appendCronDetailLog(db, cronDetailLogEntry{
				DetailID:   item.ID,
				MetaID:     item.MetaID,
				AgentID:    item.AgentID,
				ChatID:     item.ChatID,
				TaskType:   item.Type,
				Action:     "delete",
				ExecTime:   item.ExecTime,
				Model:      item.Model,
				Thinking:   item.Thinking,
				Content:    item.Content,
				Started:    item.Started,
				OccurredAt: cronLogTimestamp(),
			})
		}
	}
	return affected, detailIDs, nil
}

func loadCronMetaLogMap(queryer interface {
	Query(string, ...interface{}) (*sql.Rows, error)
}, metaIDs []int) (map[int]cronMetaResult, error) {
	result := make(map[int]cronMetaResult, len(metaIDs))
	if len(metaIDs) == 0 {
		return result, nil
	}
	rows, err := queryer.Query(fmt.Sprintf(`SELECT id, cycle, raw_time, agent_id, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, cron, content, response_schema, chat_id, task_type FROM task_meta WHERE id IN (%s)`, placeholders(len(metaIDs))), intsToInterfaces(metaIDs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item cronMetaResult
		var th, verify, routerDisable int
		if err := rows.Scan(&item.ID, &item.Cycle, &item.RawTime, &item.AgentID, &item.Model, &th, &item.ReasoningEffort, &item.CapabilityEnabled, &item.CapabilityLevel, &verify, &routerDisable, &item.Cron, &item.Content, &item.ResponseSchema, &item.ChatID, &item.Type); err != nil {
			return nil, err
		}
		item.Type = sharedutil.NormalizeTaskType(item.Type)
		item.Thinking = th != 0
		item.ReasoningEffort = normalizeReasoningEffort(item.ReasoningEffort)
		item.Verify = verify != 0
		item.RouterDisable = routerDisable != 0
		result[item.ID] = item
	}
	return result, rows.Err()
}

func loadCronDetailsByMetaIDs(queryer interface {
	Query(string, ...interface{}) (*sql.Rows, error)
}, metaIDs []int, unfinishedOnly bool) ([]cronDetailResult, error) {
	if len(metaIDs) == 0 {
		return []cronDetailResult{}, nil
	}
	query := fmt.Sprintf(`SELECT d.id, d.meta_id, d.exec_time, d.agent_id, d.chat_id, d.task_type, d.model, d.thinking, d.reasoning_effort, d.capability_enabled, d.capability_level, d.verify, d.router_disable, d.content, d.response_schema, d.started, m.cycle, m.raw_time, m.cron
		FROM task_detail d
		LEFT JOIN task_meta m ON m.id = d.meta_id
		WHERE d.meta_id IN (%s)`, placeholders(len(metaIDs)))
	if unfinishedOnly {
		query += ` AND d.started != 3`
	}
	query += ` ORDER BY d.id`
	rows, err := queryer.Query(query, intsToInterfaces(metaIDs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []cronDetailResult
	for rows.Next() {
		var item cronDetailResult
		var th, verify, routerDisable int
		if err := rows.Scan(&item.ID, &item.MetaID, &item.ExecTime, &item.AgentID, &item.ChatID, &item.Type, &item.Model, &th, &item.ReasoningEffort, &item.CapabilityEnabled, &item.CapabilityLevel, &verify, &routerDisable, &item.Content, &item.ResponseSchema, &item.Started, &item.Cycle, &item.RawTime, &item.Cron); err != nil {
			return nil, err
		}
		item.Type = sharedutil.NormalizeTaskType(item.Type)
		item.Thinking = th != 0
		item.ReasoningEffort = normalizeReasoningEffort(item.ReasoningEffort)
		item.Verify = verify != 0
		item.RouterDisable = routerDisable != 0
		items = append(items, item)
	}
	if items == nil {
		items = []cronDetailResult{}
	}
	return items, rows.Err()
}

func loadCronDetailLogMap(db *sql.DB, detailIDs []int) (map[int]cronDetailResult, error) {
	result := make(map[int]cronDetailResult, len(detailIDs))
	if len(detailIDs) == 0 {
		return result, nil
	}
	rows, err := db.Query(fmt.Sprintf(`SELECT d.id, d.meta_id, d.exec_time, d.agent_id, d.chat_id, d.task_type, d.model, d.thinking, d.reasoning_effort, d.capability_enabled, d.capability_level, %s, %s, d.content, d.response_schema, d.started, m.cycle, m.raw_time, m.cron
		FROM task_detail d
		LEFT JOIN task_meta m ON m.id = d.meta_id
		WHERE d.id IN (%s)`, "d.verify", "d.router_disable", placeholders(len(detailIDs))), intsToInterfaces(detailIDs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item cronDetailResult
		var th, verify, routerDisable int
		if err := rows.Scan(&item.ID, &item.MetaID, &item.ExecTime, &item.AgentID, &item.ChatID, &item.Type, &item.Model, &th, &item.ReasoningEffort, &item.CapabilityEnabled, &item.CapabilityLevel, &verify, &routerDisable, &item.Content, &item.ResponseSchema, &item.Started, &item.Cycle, &item.RawTime, &item.Cron); err != nil {
			return nil, err
		}
		item.Type = sharedutil.NormalizeTaskType(item.Type)
		item.Thinking = th != 0
		item.ReasoningEffort = normalizeReasoningEffort(item.ReasoningEffort)
		item.Verify = verify != 0
		item.RouterDisable = routerDisable != 0
		result[item.ID] = item
	}
	return result, rows.Err()
}

func deleteAgentCronData(db *sql.DB, agentID string) (int64, int64, error) {
	agentID = strings.TrimSpace(agentID)
	if db == nil || agentID == "" {
		return 0, 0, nil
	}
	metaItems, err := queryCronMetas(db, cronMetaFilter{AgentID: agentID})
	if err != nil {
		return 0, 0, err
	}
	detailItems, err := queryCronDetails(db, cronDetailFilter{AgentID: agentID})
	if err != nil {
		return 0, 0, err
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	detailRes, err := tx.Exec(`DELETE FROM task_detail WHERE agent_id = ?`, agentID)
	if err != nil {
		return 0, 0, err
	}
	detailAffected, err := detailRes.RowsAffected()
	if err != nil {
		return 0, 0, err
	}
	metaRes, err := tx.Exec(`DELETE FROM task_meta WHERE agent_id = ?`, agentID)
	if err != nil {
		return 0, 0, err
	}
	metaAffected, err := metaRes.RowsAffected()
	if err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}

	for _, item := range detailItems {
		appendCronDetailLog(db, cronDetailLogEntry{
			DetailID:      item.ID,
			MetaID:        item.MetaID,
			AgentID:       item.AgentID,
			ChatID:        item.ChatID,
			TaskType:      item.Type,
			Action:        "delete_agent",
			ExecTime:      item.ExecTime,
			Model:         item.Model,
			Thinking:      item.Thinking,
			RouterDisable: item.RouterDisable,
			Content:       item.Content,
			Started:       item.Started,
			OccurredAt:    cronLogTimestamp(),
		})
	}
	for _, item := range metaItems {
		appendCronMetaLog(db, cronMetaLogEntry{
			MetaID:        item.ID,
			AgentID:       item.AgentID,
			ChatID:        item.ChatID,
			TaskType:      item.Type,
			Action:        "delete_agent",
			Cycle:         item.Cycle,
			RawTime:       item.RawTime,
			Model:         item.Model,
			Thinking:      item.Thinking,
			RouterDisable: item.RouterDisable,
			Cron:          item.Cron,
			Content:       item.Content,
			CreatedAt:     cronLogTimestamp(),
		})
	}
	return metaAffected, detailAffected, nil
}

func placeholders(n int) string {
	items := make([]string, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, "?")
	}
	return strings.Join(items, ",")
}

func intsToInterfaces(items []int) []interface{} {
	values := make([]interface{}, 0, len(items))
	for _, item := range items {
		values = append(values, item)
	}
	return values
}

func buildCronMetaFilter(opts cronQueryOptions) (cronMetaFilter, error) {
	startFrom, startTo, err := resolveTimeRange(opts.Time, opts.Date, opts.From, opts.To, false)
	if err != nil {
		return cronMetaFilter{}, err
	}
	return cronMetaFilter{
		AgentID:   strings.TrimSpace(opts.AgentID),
		ChatID:    strings.TrimSpace(opts.ChatID),
		TaskType:  strings.TrimSpace(opts.TaskType),
		Model:     strings.TrimSpace(opts.Model),
		Content:   strings.TrimSpace(opts.Content),
		Cycle:     opts.Cycle,
		StartFrom: startFrom,
		StartTo:   startTo,
	}, nil
}

func buildCronDetailFilter(opts cronQueryOptions) (cronDetailFilter, error) {
	metaID, err := parseCronMetaIDValue(opts.MetaID)
	if err != nil {
		return cronDetailFilter{}, err
	}
	execFrom, execTo, err := resolveTimeRange(opts.Time, opts.Date, opts.From, opts.To, !opts.IncludeHistory)
	if err != nil {
		return cronDetailFilter{}, err
	}
	return cronDetailFilter{
		MetaID:   metaID,
		AgentID:  strings.TrimSpace(opts.AgentID),
		ChatID:   strings.TrimSpace(opts.ChatID),
		TaskType: strings.TrimSpace(opts.TaskType),
		Model:    strings.TrimSpace(opts.Model),
		Content:  strings.TrimSpace(opts.Content),
		Cycle:    opts.Cycle,
		ExecFrom: execFrom,
		ExecTo:   execTo,
	}, nil
}

func buildCronDetailDeleteFilter(opts cronQueryOptions) (cronDetailFilter, error) {
	metaID, err := parseCronMetaIDValue(opts.MetaID)
	if err != nil {
		return cronDetailFilter{}, err
	}
	execFrom, execTo, err := resolveTimeRange(opts.Time, opts.Date, opts.From, opts.To, false)
	if err != nil {
		return cronDetailFilter{}, err
	}
	return cronDetailFilter{
		MetaID:   metaID,
		AgentID:  strings.TrimSpace(opts.AgentID),
		ChatID:   strings.TrimSpace(opts.ChatID),
		TaskType: strings.TrimSpace(opts.TaskType),
		Model:    strings.TrimSpace(opts.Model),
		Content:  strings.TrimSpace(opts.Content),
		Cycle:    opts.Cycle,
		ExecFrom: execFrom,
		ExecTo:   execTo,
	}, nil
}

func parseCronMetaFilterFromRequest(r *http.Request) (cronMetaFilter, error) {
	q := r.URL.Query()
	cycle, err := parseOptionalIntValue(q.Get("cycle"))
	if err != nil {
		return cronMetaFilter{}, err
	}
	status, err := parseCronStatusFilter(q.Get("status"))
	if err != nil {
		return cronMetaFilter{}, err
	}
	filter, err := buildCronMetaFilter(cronQueryOptions{
		AgentID:  firstNonEmpty(q.Get("agentId"), q.Get("agent")),
		ChatID:   firstNonEmpty(q.Get("chatId"), q.Get("chat")),
		TaskType: q.Get("type"),
		Model:    q.Get("model"),
		Content:  q.Get("content"),
		Cycle:    cycle,
		Time:     firstNonEmpty(q.Get("time"), q.Get("rawTime"), q.Get("raw-time"), q.Get("start"), q.Get("startTime"), q.Get("start-time")),
		Date:     q.Get("date"),
		From:     firstNonEmpty(q.Get("from"), q.Get("startFrom"), q.Get("start-from")),
		To:       firstNonEmpty(q.Get("to"), q.Get("startTo"), q.Get("start-to")),
	})
	if err != nil {
		return cronMetaFilter{}, err
	}
	filter.RecurringOnly = q.Get("recurringOnly") == "1"
	filter.Status = status
	return filter, nil
}

func parseCronDetailFilterFromRequest(r *http.Request) (cronDetailFilter, error) {
	q := r.URL.Query()
	cycle, err := parseOptionalIntValue(q.Get("cycle"))
	if err != nil {
		return cronDetailFilter{}, err
	}
	status, err := parseCronStatusFilter(q.Get("status"))
	if err != nil {
		return cronDetailFilter{}, err
	}
	filter, err := buildCronDetailFilter(cronQueryOptions{
		MetaID:         firstNonEmpty(q.Get("metaId"), q.Get("meta"), q.Get("id")),
		AgentID:        firstNonEmpty(q.Get("agentId"), q.Get("agent")),
		ChatID:         firstNonEmpty(q.Get("chatId"), q.Get("chat")),
		TaskType:       q.Get("type"),
		Model:          q.Get("model"),
		Content:        q.Get("content"),
		Cycle:          cycle,
		Time:           firstNonEmpty(q.Get("time"), q.Get("execTime"), q.Get("exec-time")),
		Date:           q.Get("date"),
		From:           firstNonEmpty(q.Get("from"), q.Get("execFrom"), q.Get("exec-from")),
		To:             firstNonEmpty(q.Get("to"), q.Get("execTo"), q.Get("exec-to")),
		IncludeHistory: q.Get("history") == "1",
	})
	if err != nil {
		return cronDetailFilter{}, err
	}
	filter.Status = status
	return filter, nil
}

func parseCronDetailDeleteFilterFromRequest(r *http.Request) (cronDetailFilter, error) {
	q := r.URL.Query()
	cycle, err := parseOptionalIntValue(q.Get("cycle"))
	if err != nil {
		return cronDetailFilter{}, err
	}
	return buildCronDetailDeleteFilter(cronQueryOptions{
		MetaID:   firstNonEmpty(q.Get("metaId"), q.Get("meta"), q.Get("id")),
		AgentID:  firstNonEmpty(q.Get("agentId"), q.Get("agent")),
		ChatID:   firstNonEmpty(q.Get("chatId"), q.Get("chat")),
		TaskType: q.Get("type"),
		Model:    q.Get("model"),
		Content:  q.Get("content"),
		Cycle:    cycle,
		Time:     firstNonEmpty(q.Get("time"), q.Get("execTime"), q.Get("exec-time")),
		Date:     q.Get("date"),
		From:     firstNonEmpty(q.Get("from"), q.Get("execFrom"), q.Get("exec-from")),
		To:       firstNonEmpty(q.Get("to"), q.Get("execTo"), q.Get("exec-to")),
	})
}

func escapeCronLikeContains(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func queryCronMetas(db *sql.DB, filter cronMetaFilter) ([]cronMetaResult, error) {
	query := `SELECT id, cycle, raw_time, agent_id, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, cron, content, response_schema, chat_id, task_type,
		COALESCE((SELECT GROUP_CONCAT(DISTINCT status_detail.started) FROM task_detail status_detail WHERE status_detail.meta_id = task_meta.id), '')
		FROM task_meta WHERE 1=1`
	args := make([]interface{}, 0, 10)
	if filter.AgentID != "" {
		query += ` AND agent_id = ?`
		args = append(args, filter.AgentID)
	}
	if filter.ChatID != "" {
		query += ` AND chat_id = ?`
		args = append(args, filter.ChatID)
	}
	if filter.TaskType != "" {
		query += ` AND task_type = ?`
		args = append(args, filter.TaskType)
	}
	if filter.Model != "" {
		query += ` AND model = ?`
		args = append(args, filter.Model)
	}
	if filter.Content != "" {
		query += ` AND content LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeCronLikeContains(filter.Content)+"%")
	}
	if filter.RecurringOnly {
		query += ` AND cycle <> 0`
	}
	if filter.Status != nil {
		query += ` AND EXISTS (SELECT 1 FROM task_detail status_detail WHERE status_detail.meta_id = task_meta.id AND status_detail.started = ?)`
		args = append(args, *filter.Status)
	}
	if filter.Cycle != nil {
		query += ` AND cycle = ?`
		args = append(args, *filter.Cycle)
	}
	if filter.StartFrom != nil || filter.StartTo != nil {
		query += ` AND raw_time <> ''`
	}
	if filter.StartFrom != nil {
		query += ` AND raw_time >= ?`
		args = append(args, filter.StartFrom.Format("2006-01-02 15:04"))
	}
	if filter.StartTo != nil {
		query += ` AND raw_time <= ?`
		args = append(args, filter.StartTo.Format("2006-01-02 15:04"))
	}
	query += ` ORDER BY raw_time DESC, id DESC`

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}

	metas := make([]cronMetaResult, 0)
	for rows.Next() {
		var (
			item          cronMetaResult
			th            int
			verify        int
			routerDisable int
		)
		if err := rows.Scan(&item.ID, &item.Cycle, &item.RawTime, &item.AgentID, &item.Model, &th, &item.ReasoningEffort, &item.CapabilityEnabled, &item.CapabilityLevel, &verify, &routerDisable, &item.Cron, &item.Content, &item.ResponseSchema, &item.ChatID, &item.Type, &item.DetailStatuses); err != nil {
			return nil, err
		}
		item.Type = sharedutil.NormalizeTaskType(item.Type)
		item.Thinking = th != 0
		item.Verify = verify != 0
		item.RouterDisable = routerDisable != 0
		metas = append(metas, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if metas == nil {
		metas = []cronMetaResult{}
	}
	for _, item := range metas {
		appendCronMetaLog(db, cronMetaLogEntry{
			MetaID:         item.ID,
			AgentID:        item.AgentID,
			ChatID:         item.ChatID,
			TaskType:       item.Type,
			Action:         "select",
			Cycle:          item.Cycle,
			RawTime:        item.RawTime,
			Model:          item.Model,
			Thinking:       item.Thinking,
			Verify:         item.Verify,
			Cron:           item.Cron,
			Content:        item.Content,
			ResponseSchema: item.ResponseSchema,
			CreatedAt:      cronLogTimestamp(),
		})
	}
	return metas, nil
}

func queryCronDetails(db *sql.DB, filter cronDetailFilter) ([]cronDetailResult, error) {
	query := `SELECT d.id, d.meta_id, d.exec_time, d.agent_id, d.chat_id, d.meta_ref, d.task_type, d.model, d.thinking, d.reasoning_effort, d.capability_enabled, d.capability_level, d.verify, d.router_disable, d.content, d.response_schema, d.result_content, d.replied_at, d.started, m.cycle, m.raw_time, m.cron
		FROM task_detail d
		INNER JOIN task_meta m ON m.id = d.meta_id
		WHERE 1=1`
	args := make([]interface{}, 0, 12)
	if filter.MetaID != nil {
		query += ` AND d.meta_id = ?`
		args = append(args, *filter.MetaID)
	}
	if filter.AgentID != "" {
		query += ` AND d.agent_id = ?`
		args = append(args, filter.AgentID)
	}
	if filter.ChatID != "" {
		query += ` AND d.chat_id = ?`
		args = append(args, filter.ChatID)
	}
	if filter.TaskType != "" {
		query += ` AND d.task_type = ?`
		args = append(args, filter.TaskType)
	}
	if filter.Model != "" {
		query += ` AND d.model = ?`
		args = append(args, filter.Model)
	}
	if filter.Content != "" {
		query += ` AND d.content LIKE ? ESCAPE '\'`
		args = append(args, "%"+escapeCronLikeContains(filter.Content)+"%")
	}
	if filter.Cycle != nil {
		query += ` AND m.cycle = ?`
		args = append(args, *filter.Cycle)
	}
	if filter.Status != nil {
		query += ` AND d.started = ?`
		args = append(args, *filter.Status)
	}
	if filter.ExecFrom != nil {
		query += ` AND d.exec_time >= ?`
		args = append(args, filter.ExecFrom.Unix())
	}
	if filter.ExecTo != nil {
		query += ` AND d.exec_time <= ?`
		args = append(args, filter.ExecTo.Unix())
	}
	query += ` ORDER BY d.exec_time DESC, d.id DESC`

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}

	details := make([]cronDetailResult, 0)
	for rows.Next() {
		var (
			item          cronDetailResult
			th            int
			verify        int
			routerDisable int
		)
		if err := rows.Scan(&item.ID, &item.MetaID, &item.ExecTime, &item.AgentID, &item.ChatID, &item.MetaRef, &item.Type, &item.Model, &th, &item.ReasoningEffort, &item.CapabilityEnabled, &item.CapabilityLevel, &verify, &routerDisable, &item.Content, &item.ResponseSchema, &item.ResultContent, &item.RepliedAt, &item.Started, &item.Cycle, &item.RawTime, &item.Cron); err != nil {
			return nil, err
		}
		item.Type = sharedutil.NormalizeTaskType(item.Type)
		item.Thinking = th != 0
		item.Verify = verify != 0
		item.RouterDisable = routerDisable != 0
		details = append(details, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if details == nil {
		details = []cronDetailResult{}
	}
	for _, item := range details {
		appendCronDetailLog(db, cronDetailLogEntry{
			DetailID:       item.ID,
			MetaID:         item.MetaID,
			AgentID:        item.AgentID,
			ChatID:         item.ChatID,
			TaskType:       item.Type,
			Action:         "select",
			ExecTime:       item.ExecTime,
			Model:          item.Model,
			Thinking:       item.Thinking,
			Verify:         item.Verify,
			RouterDisable:  item.RouterDisable,
			Content:        item.Content,
			ResponseSchema: item.ResponseSchema,
			Started:        item.Started,
			OccurredAt:     cronLogTimestamp(),
		})
	}
	return details, nil
}

func hasHelpFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

func cronLogTimestamp() string {
	return time.Now().Format("2006-01-02T15:04:05.000")
}

func appendCronMetaLog(db *sql.DB, entry cronMetaLogEntry) {
	if db == nil {
		return
	}
	_, err := db.Exec(`INSERT INTO cron_meta_log (meta_id, agent_id, chat_id, task_type, action, cycle, raw_time, model, thinking, capability_enabled, capability_level, verify, router_disable, cron, content, response_schema, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, entry.MetaID, entry.AgentID, entry.ChatID, entry.TaskType, entry.Action, entry.Cycle, entry.RawTime, entry.Model, boolToInt(entry.Thinking), boolToInt(entry.CapabilityEnabled), normalizeCapabilityLevel(entry.CapabilityLevel), boolToInt(entry.Verify), boolToInt(entry.RouterDisable), entry.Cron, entry.Content, entry.ResponseSchema, entry.CreatedAt)
	if err != nil {
		log.Printf("[cron] append meta log failed: %v", err)
	}
}

func appendCronDetailLog(db *sql.DB, entry cronDetailLogEntry) {
	if db == nil {
		return
	}
	_, err := db.Exec(`INSERT INTO cron_detail_log (detail_id, meta_id, agent_id, chat_id, task_type, action, exec_time, model, thinking, capability_enabled, capability_level, verify, router_disable, content, response_schema, started, occurred_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, entry.DetailID, entry.MetaID, entry.AgentID, entry.ChatID, entry.TaskType, entry.Action, entry.ExecTime, entry.Model, boolToInt(entry.Thinking), boolToInt(entry.CapabilityEnabled), normalizeCapabilityLevel(entry.CapabilityLevel), boolToInt(entry.Verify), boolToInt(entry.RouterDisable), entry.Content, entry.ResponseSchema, entry.Started, entry.OccurredAt)
	if err != nil {
		log.Printf("[cron] append detail log failed: %v", err)
	}
}

func logCronDetailStatusByID(db *sql.DB, detailID int, action string) {
	if db == nil {
		return
	}
	row := db.QueryRow(`SELECT id, meta_id, exec_time, agent_id, chat_id, meta_ref, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, content, response_schema, started FROM task_detail WHERE id = ?`, detailID)
	var d cronDetailResult
	var th, verify, routerDisable int
	if err := row.Scan(&d.ID, &d.MetaID, &d.ExecTime, &d.AgentID, &d.ChatID, &d.MetaRef, &d.Model, &th, &d.ReasoningEffort, &d.CapabilityEnabled, &d.CapabilityLevel, &verify, &routerDisable, &d.Content, &d.ResponseSchema, &d.Started); err != nil {
		return
	}
	d.Thinking = th != 0
	d.ReasoningEffort = normalizeReasoningEffort(d.ReasoningEffort)
	d.Verify = verify != 0
	d.RouterDisable = routerDisable != 0
	appendCronDetailLog(db, cronDetailLogEntry{DetailID: d.ID, MetaID: d.MetaID, AgentID: d.AgentID, ChatID: d.ChatID, Action: action, ExecTime: d.ExecTime, Model: d.Model, Thinking: d.Thinking, CapabilityEnabled: d.CapabilityEnabled, CapabilityLevel: d.CapabilityLevel, Verify: d.Verify, RouterDisable: d.RouterDisable, Content: d.Content, ResponseSchema: d.ResponseSchema, Started: d.Started, OccurredAt: cronLogTimestamp()})
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseDeleteMetaIDFromRequest(r *http.Request) string {
	q := r.URL.Query()
	return firstNonEmpty(q.Get("id"), q.Get("metaId"), q.Get("meta"), q.Get("meta-id"))
}

func parseDeleteDetailIDFromRequest(r *http.Request) string {
	q := r.URL.Query()
	return firstNonEmpty(q.Get("detailId"), q.Get("detail"), q.Get("detail-id"))
}

// HandleCronMetadata serves POST /api/cron/detail/metadata with optional filters.
func (p *ProxyServer) HandleCronMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	filter, err := parseCronMetaFilterFromRequest(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	metas, err := queryCronMetas(db, filter)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "data": metas})
}

// HandleCronDelete serves POST /api/cron/delete with explicit id or optional filters.
func (p *ProxyServer) HandleCronDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	filter, err := parseCronMetaFilterFromRequest(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	explicitID := parseDeleteMetaIDFromRequest(r)
	if strings.TrimSpace(explicitID) == "" && filter.AgentID == "" && filter.ChatID == "" && filter.Model == "" && filter.Content == "" && filter.Cycle == nil && filter.StartFrom == nil && filter.StartTo == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "id or filter is required"})
		return
	}
	affected, deletedIDs, err := deleteCronMetas(db, filter, explicitID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "delete error: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "affected": affected, "ids": deletedIDs})
}

// HandleCronDetailDelete serves POST /api/cron/detail/delete with explicit id or optional filters.
func (p *ProxyServer) HandleCronDetailDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	filter, err := parseCronDetailDeleteFilterFromRequest(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	explicitMetaID := firstNonEmpty(r.URL.Query().Get("metaId"), r.URL.Query().Get("meta"))
	explicitDetailID := parseDeleteDetailIDFromRequest(r)
	if strings.TrimSpace(explicitMetaID) == "" && strings.TrimSpace(explicitDetailID) == "" &&
		filter.AgentID == "" && filter.ChatID == "" && filter.Model == "" && filter.Content == "" && filter.Cycle == nil && filter.ExecFrom == nil && filter.ExecTo == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "detailId, metaId or filter is required"})
		return
	}
	affected, deletedIDs, err := deleteCronDetails(db, filter, explicitDetailID, explicitMetaID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "delete error: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "affected": affected, "ids": deletedIDs})
}

// HandleCronDetailList serves POST /api/cron/detail/list with optional filters.
func (p *ProxyServer) HandleCronDetailList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	filter, err := parseCronDetailFilterFromRequest(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	details, err := queryCronDetails(db, filter)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "data": details})
}

// HandleCronDetailStatus serves POST /api/cron/detail/status?agentId=xxx&detailId=yyy&status=zzz
func (p *ProxyServer) HandleCronDetailStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := r.URL.Query().Get("agentId")
	detailID := r.URL.Query().Get("detailId")
	status := r.URL.Query().Get("status")
	if agentID == "" || detailID == "" || status == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "agentId, detailId and status are required"})
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	res, err := db.Exec(`UPDATE task_detail SET started = ? WHERE id = ? AND agent_id = ?`, status, detailID, agentID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "update error: " + err.Error()})
		return
	}
	n, _ := res.RowsAffected()
	if detailInt, parseErr := strconv.Atoi(detailID); parseErr == nil && n > 0 {
		logCronDetailStatusByID(db, detailInt, "update_status")
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "affected": n})
}

type restoreRecord struct {
	ID           int    `json:"id"`
	AgentID      string `json:"agentId"`
	ChatID       string `json:"chatId"`
	ChatType     string `json:"chatType"`
	Role         string `json:"role"`
	ResponseType string `json:"responseType"`
	Content      string `json:"content"`
	LogType      int    `json:"logType,omitempty"`
	CreatedAt    string `json:"createdAt"`
}

type restoreHistoryMeta struct {
	HasMore        bool   `json:"hasMore"`
	BeforeTimeline string `json:"beforeTimeline,omitempty"`
	BeforeID       int    `json:"beforeId,omitempty"`
}

// sessionRecoveryCandidate contains only the data required to list a session
// that can be rebuilt later through the existing /api/restore path.
type sessionRecoveryCandidate struct {
	AgentID     string `json:"agentId"`
	ChatID      string `json:"chatId"`
	LastPrompt  string `json:"lastPrompt"`
	CompletedAt string `json:"completedAt"`
}

const (
	sessionRecoveryCandidatePageSize = 10
	maxSessionRecoveryCandidatePage  = 100000
)

func normalizeSessionRecoveryCandidatePage(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return 1, nil
	}
	page, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || page <= 0 || page > maxSessionRecoveryCandidatePage {
		return 0, fmt.Errorf("page must be between 1 and %d", maxSessionRecoveryCandidatePage)
	}
	return page, nil
}

func extractSessionRecoveryPrompt(raw string) string {
	var request map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &request); err != nil {
		return ""
	}
	messages, ok := request["messages"].([]interface{})
	if !ok {
		return ""
	}
	for i := len(messages) - 1; i >= 0; i-- {
		message, ok := messages[i].(map[string]interface{})
		if !ok || strings.TrimSpace(fmt.Sprint(message["role"])) != "user" {
			continue
		}
		switch content := message["content"].(type) {
		case string:
			return strings.TrimSpace(content)
		case []interface{}:
			parts := make([]string, 0, len(content))
			for _, item := range content {
				switch value := item.(type) {
				case string:
					parts = append(parts, value)
				case map[string]interface{}:
					if text, ok := value["text"].(string); ok {
						parts = append(parts, text)
					}
				}
			}
			return strings.TrimSpace(strings.Join(parts, ""))
		default:
			return strings.TrimSpace(fmt.Sprint(content))
		}
	}
	return ""
}

func normalizeSessionRecoveryExcludedChatIDs(values []string) []string {
	seen := make(map[string]struct{})
	chatIDs := make([]string, 0, len(values))
	for _, value := range values {
		chatID := strings.TrimSpace(value)
		if chatID == "" {
			continue
		}
		if _, exists := seen[chatID]; exists {
			continue
		}
		seen[chatID] = struct{}{}
		chatIDs = append(chatIDs, chatID)
	}
	return chatIDs
}

func querySessionRecoveryCandidates(db *sql.DB, page int, excludedChatIDs []string) ([]sessionRecoveryCandidate, bool, error) {
	if db == nil {
		return nil, false, fmt.Errorf("db not ready")
	}
	page = max(page, 1)
	offset := (page - 1) * sessionRecoveryCandidatePageSize
	args := []interface{}{chatTypePageSession}
	query := `
		SELECT a.agent_id, a.chat_id, q.content, a.created_at
		FROM chat_log AS a
		JOIN chat_log AS q ON q.id = (
			SELECT previous.id
			FROM chat_log AS previous
			WHERE previous.chat_id = a.chat_id
			  AND previous.role = 'Q'
			  AND (previous.created_at < a.created_at OR (previous.created_at = a.created_at AND previous.id < a.id))
			ORDER BY previous.created_at DESC, previous.id DESC
			LIMIT 1
		)
		WHERE a.chat_type = ?
		  AND a.role = 'A'
		  AND a.response_type = 'normal'
		  AND instr(a.content, '[DONE]') > 0
		  AND a.id = (
			SELECT latest.id
			FROM chat_log AS latest
			WHERE latest.chat_id = a.chat_id
			  AND latest.chat_type = ?
			  AND latest.role = 'A'
			  AND latest.response_type = 'normal'
			  AND instr(latest.content, '[DONE]') > 0
			ORDER BY latest.created_at DESC, latest.id DESC
			LIMIT 1
		)`
	args = append(args, chatTypePageSession)
	excludedChatIDs = normalizeSessionRecoveryExcludedChatIDs(excludedChatIDs)
	if len(excludedChatIDs) > 0 {
		placeholders := make([]string, 0, len(excludedChatIDs))
		for _, chatID := range excludedChatIDs {
			placeholders = append(placeholders, "?")
			args = append(args, chatID)
		}
		query += ` AND a.chat_id NOT IN (` + strings.Join(placeholders, ",") + `)`
	}
	query += ` ORDER BY a.created_at DESC, a.id DESC LIMIT ? OFFSET ?`
	args = append(args, sessionRecoveryCandidatePageSize+1, offset)
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	candidates := make([]sessionRecoveryCandidate, 0, sessionRecoveryCandidatePageSize+1)
	for rows.Next() {
		var candidate sessionRecoveryCandidate
		var rawPrompt string
		if err := rows.Scan(&candidate.AgentID, &candidate.ChatID, &rawPrompt, &candidate.CompletedAt); err != nil {
			return nil, false, err
		}
		candidate.ChatID = strings.TrimSpace(candidate.ChatID)
		candidate.LastPrompt = extractSessionRecoveryPrompt(rawPrompt)
		if candidate.ChatID == "" || candidate.LastPrompt == "" {
			continue
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(candidates) > sessionRecoveryCandidatePageSize
	if hasMore {
		candidates = candidates[:sessionRecoveryCandidatePageSize]
	}
	return candidates, hasMore, nil
}

func normalizeRestoreRecord(rec *restoreRecord) {
	if rec == nil {
		return
	}
	rec.ChatType = normalizeChatType(rec.ChatType)
	rec.ResponseType = normalizeResponseType(rec.ResponseType)
}

func restoreRecordBeforeCursor(rec restoreRecord, beforeTimeline string, beforeID int) bool {
	if strings.TrimSpace(beforeTimeline) == "" {
		return true
	}
	if rec.CreatedAt < beforeTimeline {
		return true
	}
	if rec.CreatedAt > beforeTimeline {
		return false
	}
	if beforeID > 0 {
		return rec.ID < beforeID
	}
	return false
}

func queryRestoreForwardRecords(db *sql.DB, agentID, chatID, timeline string, lastID int) ([]restoreRecord, error) {
	query := `SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at FROM chat_log WHERE chat_id = ? AND created_at > ? ORDER BY id`
	args := []interface{}{chatID, timeline}
	if strings.TrimSpace(agentID) != "" {
		query = `SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at FROM chat_log WHERE agent_id = ? AND chat_id = ? AND created_at > ? ORDER BY id`
		args = []interface{}{agentID, chatID, timeline}
	}
	if lastID > 0 {
		query = `SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at FROM chat_log WHERE chat_id = ? AND (created_at > ? OR (created_at = ? AND id > ?)) ORDER BY id`
		args = []interface{}{chatID, timeline, timeline, lastID}
		if strings.TrimSpace(agentID) != "" {
			query = `SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at FROM chat_log WHERE agent_id = ? AND chat_id = ? AND (created_at > ? OR (created_at = ? AND id > ?)) ORDER BY id`
			args = []interface{}{agentID, chatID, timeline, timeline, lastID}
		}
	}
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]restoreRecord, 0)
	for rows.Next() {
		var rec restoreRecord
		if err := rows.Scan(&rec.ID, &rec.AgentID, &rec.ChatID, &rec.ChatType, &rec.Role, &rec.ResponseType, &rec.Content, &rec.CreatedAt); err != nil {
			return nil, err
		}
		normalizeRestoreRecord(&rec)
		records = append(records, rec)
	}
	return records, rows.Err()
}

func appendRestoreCLIRecords(records []restoreRecord, entries []eventlog.Entry) []restoreRecord {
	if len(entries) == 0 {
		return records
	}
	for _, item := range entries {
		rec := restoreRecord{
			ID:           item.ID,
			AgentID:      item.AgentID,
			ChatID:       item.ChatID,
			ChatType:     chatTypePageSession,
			ResponseType: "normal",
			Content:      item.Content,
			LogType:      item.Type,
			CreatedAt:    item.CreatedAt,
		}
		if item.Type == eventlog.TypeCLIGet {
			rec.Role = "cli/get"
		} else {
			rec.Role = "cli/pub"
		}
		records = append(records, rec)
	}
	return records
}

func sortRestoreRecords(records []restoreRecord) {
	sort.Slice(records, func(i, j int) bool {
		if records[i].CreatedAt == records[j].CreatedAt {
			return records[i].ID < records[j].ID
		}
		return records[i].CreatedAt < records[j].CreatedAt
	})
}

func restoreHistoryQueryBase(agentID, chatID, beforeTimeline string, beforeID int) (string, []interface{}) {
	trimmedAgentID := strings.TrimSpace(agentID)
	trimmedChatID := strings.TrimSpace(chatID)
	trimmedBeforeTimeline := strings.TrimSpace(beforeTimeline)
	query := ` FROM chat_log WHERE chat_id = ?`
	args := []interface{}{trimmedChatID}
	if trimmedAgentID != "" {
		query = ` FROM chat_log WHERE agent_id = ? AND chat_id = ?`
		args = []interface{}{trimmedAgentID, trimmedChatID}
	}
	if trimmedBeforeTimeline != "" {
		if beforeID > 0 {
			query += ` AND (created_at < ? OR (created_at = ? AND id < ?))`
			args = append(args, trimmedBeforeTimeline, trimmedBeforeTimeline, beforeID)
		} else {
			query += ` AND created_at < ?`
			args = append(args, trimmedBeforeTimeline)
		}
	}
	return query, args
}

func queryRestoreRecords(db *sql.DB, query string, args ...interface{}) ([]restoreRecord, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]restoreRecord, 0)
	for rows.Next() {
		var rec restoreRecord
		if err := rows.Scan(&rec.ID, &rec.AgentID, &rec.ChatID, &rec.ChatType, &rec.Role, &rec.ResponseType, &rec.Content, &rec.CreatedAt); err != nil {
			return nil, err
		}
		normalizeRestoreRecord(&rec)
		records = append(records, rec)
	}
	return records, rows.Err()
}

func queryRestoreHistoryRecords(db *sql.DB, agentID, chatID, beforeTimeline string, beforeID, limit int) ([]restoreRecord, *restoreHistoryMeta, error) {
	if limit <= 0 {
		limit = 120
	}
	baseQuery, baseArgs := restoreHistoryQueryBase(agentID, chatID, beforeTimeline, beforeID)
	tailArgs := append(append([]interface{}{}, baseArgs...), limit)
	tail, err := queryRestoreRecords(db,
		`SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at`+baseQuery+` ORDER BY created_at DESC, id DESC LIMIT ?`,
		tailArgs...,
	)
	if err != nil {
		return nil, nil, err
	}
	if len(tail) == 0 {
		return []restoreRecord{}, &restoreHistoryMeta{HasMore: false}, nil
	}

	oldestTail := tail[len(tail)-1]
	firstRecord := oldestTail
	if oldestTail.Role != "Q" {
		anchorArgs := append(append([]interface{}{}, baseArgs...), "Q", oldestTail.CreatedAt, oldestTail.CreatedAt, oldestTail.ID)
		anchor, err := queryRestoreRecords(db,
			`SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at`+baseQuery+` AND role = ? AND (created_at < ? OR (created_at = ? AND id < ?)) ORDER BY created_at DESC, id DESC LIMIT 1`,
			anchorArgs...,
		)
		if err != nil {
			return nil, nil, err
		}
		if len(anchor) > 0 {
			firstRecord = anchor[0]
		}
	}

	recordArgs := append(append([]interface{}{}, baseArgs...), firstRecord.CreatedAt, firstRecord.CreatedAt, firstRecord.ID)
	records, err := queryRestoreRecords(db,
		`SELECT id, agent_id, chat_id, chat_type, role, response_type, content, created_at`+baseQuery+` AND (created_at > ? OR (created_at = ? AND id >= ?)) ORDER BY created_at, id`,
		recordArgs...,
	)
	if err != nil {
		return nil, nil, err
	}

	hasMoreArgs := append(append([]interface{}{}, baseArgs...), firstRecord.CreatedAt, firstRecord.CreatedAt, firstRecord.ID)
	var hasMore bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1`+baseQuery+` AND (created_at < ? OR (created_at = ? AND id < ?)) LIMIT 1)`, hasMoreArgs...).Scan(&hasMore); err != nil {
		return nil, nil, err
	}
	meta := &restoreHistoryMeta{HasMore: hasMore}
	if hasMore {
		meta.BeforeTimeline = firstRecord.CreatedAt
		meta.BeforeID = firstRecord.ID
	}
	return records, meta, nil
}

// HandleRestore serves POST /api/restore?chat=yyy&timeline=zzz
func (p *ProxyServer) HandleRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := r.URL.Query().Get("agentId")
	chatID := r.URL.Query().Get("chat")
	timeline := r.URL.Query().Get("timeline")
	lastIDStr := r.URL.Query().Get("lastId")
	historyMode := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("history")), "1") || strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("history")), "true")
	if chatID == "" || (!historyMode && timeline == "") {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "chat and timeline are required"})
		return
	}
	lastID := 0
	if lastIDStr != "" {
		if parsed, err := strconv.Atoi(lastIDStr); err == nil && parsed > 0 {
			lastID = parsed
		}
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	initChatTable(db)

	if historyMode {
		beforeTimeline := r.URL.Query().Get("beforeTimeline")
		beforeID := 0
		if raw := strings.TrimSpace(r.URL.Query().Get("beforeId")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				beforeID = parsed
			}
		}
		limit := 120
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				limit = parsed
			}
		}
		records, history, err := queryRestoreHistoryRecords(db, agentID, chatID, beforeTimeline, beforeID, limit)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "data": records, "history": history})
		return
	}

	records, err := queryRestoreForwardRecords(db, agentID, chatID, timeline, lastID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
		return
	}
	eventLogger, loggerErr := getEventLogger()
	if loggerErr == nil && eventLogger != nil {
		entries, queryErr := eventLogger.Query(agentID, chatID, timeline, eventlog.TypeCLIGet, eventlog.TypeCLIPub)
		if queryErr == nil {
			records = appendRestoreCLIRecords(records, entries)
		}
	}
	sortRestoreRecords(records)
	if records == nil {
		records = []restoreRecord{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "data": records})
}

func (p *ProxyServer) HandleSessionRecoveryCandidates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	page, err := normalizeSessionRecoveryCandidatePage(r.URL.Query().Get("page"))
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
		return
	}
	db, err := getDataDB()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "db error: " + err.Error()})
		return
	}
	initChatTable(db)
	candidates, hasMore, err := querySessionRecoveryCandidates(db, page, r.URL.Query()["exclude"])
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "query error: " + err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   0,
		"page":     page,
		"pageSize": sessionRecoveryCandidatePageSize,
		"hasMore":  hasMore,
		"sessions": candidates,
	})
}

type roundLogRecord struct {
	ID        int
	AgentID   string
	ChatID    string
	LogType   int
	TypeLabel string
	Content   string
	CreatedAt string
}

type roundLogOptions struct {
	Round int
	Start string
	Close string
}

const roundLogStorageTimeLayout = "2006-01-02T15:04:05.000"

func (p *ProxyServer) getWorkspaceByAgentID(agentID string) (string, error) {
	metadata, err := getAgentOutput(p.AgentDir, p.currentDeviceID(), p.CacheTTL)
	if err != nil {
		return "", err
	}
	for _, agent := range metadata.Agents {
		if agent.AgentID == agentID {
			return agent.Workspace, nil
		}
	}
	return "", fmt.Errorf("agent not found: %s", agentID)
}

func formatRoundLogTime(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	layouts := []string{
		roundLogStorageTimeLayout,
		"2006-01-02T15:04:05",
		time.RFC3339Nano,
		time.RFC3339,
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("2006-01-02 15:04:05")
		}
	}
	return value
}

func markdownEscapeCell(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.ReplaceAll(value, "|", "\\|")
	value = strings.ReplaceAll(value, "\n", "<br>")
	return value
}

func parseRoundLogTimeValue(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	layouts := []struct {
		layout      string
		withLocalTZ bool
	}{
		{layout: "2006-01-02 15:04:05", withLocalTZ: true},
		{layout: roundLogStorageTimeLayout, withLocalTZ: true},
		{layout: "2006-01-02T15:04:05", withLocalTZ: true},
		{layout: time.RFC3339Nano},
		{layout: time.RFC3339},
	}
	for _, layout := range layouts {
		var (
			parsed time.Time
			err    error
		)
		if layout.withLocalTZ {
			parsed, err = time.ParseInLocation(layout.layout, value, time.Local)
		} else {
			parsed, err = time.Parse(layout.layout, value)
		}
		if err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time format: %s", value)
}

func normalizeRoundLogBoundary(value string, isClose bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	parsed, err := parseRoundLogTimeValue(value)
	if err != nil {
		return "", err
	}
	if isClose {
		switch {
		case len(value) == len("2006-01-02 15:04:05"):
			parsed = parsed.Add(999 * time.Millisecond)
		case len(value) == len("2006-01-02T15:04:05"):
			parsed = parsed.Add(999 * time.Millisecond)
		}
	}
	return parsed.Format(roundLogStorageTimeLayout), nil
}

func normalizeRoundLogOptions(opts roundLogOptions) (roundLogOptions, error) {
	if opts.Round < 0 {
		return opts, fmt.Errorf("round must be a positive integer")
	}
	startRaw := strings.TrimSpace(opts.Start)
	closeRaw := strings.TrimSpace(opts.Close)
	if opts.Round == 0 && startRaw == "" {
		return opts, fmt.Errorf("round or start is required")
	}
	if opts.Round == 0 && startRaw == "" {
		opts.Round = 1
	}
	if startRaw != "" {
		startValue, err := normalizeRoundLogBoundary(startRaw, false)
		if err != nil {
			return opts, fmt.Errorf("start %w", err)
		}
		opts.Start = startValue
	} else {
		opts.Start = ""
	}
	if closeRaw != "" {
		closeValue, err := normalizeRoundLogBoundary(closeRaw, true)
		if err != nil {
			return opts, fmt.Errorf("close %w", err)
		}
		opts.Close = closeValue
	} else {
		opts.Close = ""
	}
	if opts.Start != "" && opts.Close != "" {
		if opts.Close < opts.Start {
			return opts, fmt.Errorf("close must be greater than or equal to start")
		}
	}
	return opts, nil
}

func filterRoundLogEntries(entries []eventlog.Entry, opts roundLogOptions) []eventlog.Entry {
	if len(entries) == 0 {
		return []eventlog.Entry{}
	}
	startIdx := 0
	if opts.Round > 0 {
		requestIndexes := make([]int, 0)
		for idx, item := range entries {
			if item.Type == eventlog.TypeChatCompletionRequest {
				requestIndexes = append(requestIndexes, idx)
			}
		}
		if len(requestIndexes) == 0 {
			return []eventlog.Entry{}
		}
		startReq := len(requestIndexes) - opts.Round
		if startReq < 0 {
			startReq = 0
		}
		startIdx = requestIndexes[startReq]
	}

	filtered := make([]eventlog.Entry, 0, len(entries)-startIdx)
	for _, item := range entries[startIdx:] {
		createdAt := strings.TrimSpace(item.CreatedAt)
		if opts.Start != "" && createdAt < opts.Start {
			continue
		}
		if opts.Close != "" && createdAt > opts.Close {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

const defaultChatSessionLogLimit = 500

type chatSessionLogRecord struct {
	ID           int    `json:"id"`
	AgentID      string `json:"agent_id"`
	ChatID       string `json:"chat_id"`
	LogType      int    `json:"log_type"`
	LogTypeLabel string `json:"log_type_label"`
	CreatedAt    string `json:"created_at"`
	Content      string `json:"content"`
}

func normalizeChatSessionLogLimit(raw string) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return defaultChatSessionLogLimit, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit <= 0 {
		return 0, fmt.Errorf("limit must be a positive integer")
	}
	if limit > defaultChatSessionLogLimit {
		limit = defaultChatSessionLogLimit
	}
	return limit, nil
}

func normalizeChatSessionLogRange(startRaw, closeRaw string) (string, string, error) {
	startValue := ""
	closeValue := ""
	var err error
	if strings.TrimSpace(startRaw) != "" {
		startValue, err = normalizeRoundLogBoundary(startRaw, false)
		if err != nil {
			return "", "", fmt.Errorf("start %w", err)
		}
	}
	if strings.TrimSpace(closeRaw) != "" {
		closeValue, err = normalizeRoundLogBoundary(closeRaw, true)
		if err != nil {
			return "", "", fmt.Errorf("close %w", err)
		}
	}
	if startValue != "" && closeValue != "" && closeValue < startValue {
		return "", "", fmt.Errorf("close must be greater than or equal to start")
	}
	return startValue, closeValue, nil
}

func filterChatSessionLogEntries(entries []eventlog.Entry, startValue, closeValue string) []eventlog.Entry {
	if len(entries) == 0 {
		return []eventlog.Entry{}
	}
	filtered := make([]eventlog.Entry, 0, len(entries))
	for _, item := range entries {
		if item.Type != eventlog.TypeChatCompletionRequest && item.Type != eventlog.TypeChatCompletionResponse {
			continue
		}
		createdAt := strings.TrimSpace(item.CreatedAt)
		if startValue != "" && createdAt < startValue {
			continue
		}
		if closeValue != "" && createdAt > closeValue {
			continue
		}
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].CreatedAt == filtered[j].CreatedAt {
			return filtered[i].ID > filtered[j].ID
		}
		return filtered[i].CreatedAt > filtered[j].CreatedAt
	})
	return filtered
}

func buildChatSessionLogRecords(entries []eventlog.Entry, limit int) []chatSessionLogRecord {
	if limit <= 0 {
		limit = defaultChatSessionLogLimit
	}
	if len(entries) > limit {
		entries = entries[:limit]
	}
	records := make([]chatSessionLogRecord, 0, len(entries))
	for _, item := range entries {
		records = append(records, chatSessionLogRecord{
			ID:           item.ID,
			AgentID:      item.AgentID,
			ChatID:       item.ChatID,
			LogType:      item.Type,
			LogTypeLabel: buildRoundTypeLabel(item.Type),
			CreatedAt:    item.CreatedAt,
			Content:      item.Content,
		})
	}
	return records
}

func roundLogTimestamp() string {
	return time.Now().Format("20060102150405")
}

func fileSizeK(path string) (float64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return float64(info.Size()) / 1024.0, nil
}

func sanitizeLogRoundFilePart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "empty"
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"?", "_",
		"&", "_",
		"=", "_",
		" ", "_",
	)
	return replacer.Replace(value)
}

func buildRoundTypeLabel(logType int) string {
	switch logType {
	case eventlog.TypeChatCompletionRequest:
		return "SSE请求"
	case eventlog.TypeChatCompletionResponse:
		return "SSE响应"
	case eventlog.TypeCLIGet:
		return "工具请求（cli/get）"
	case eventlog.TypeCLIPub:
		return "工具响应（cli/pub）"
	default:
		return "未知"
	}
}

func collectRoundLogTextParts(value any) []string {
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		return []string{typed}
	case []any:
		out := make([]string, 0)
		for _, item := range typed {
			out = append(out, collectRoundLogTextParts(item)...)
		}
		return out
	case map[string]any:
		if text, ok := typed["text"]; ok {
			return collectRoundLogTextParts(text)
		}
		if text, ok := typed["content"]; ok {
			return collectRoundLogTextParts(text)
		}
	}
	return nil
}

func parseRoundLogJSON(content string) (map[string]any, bool) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &payload); err != nil {
		return nil, false
	}
	return payload, true
}

func extractRoundLogMessageContents(content string) []string {
	payload, ok := parseRoundLogJSON(content)
	if !ok {
		return nil
	}
	if rawMessages, ok := payload["messages"].([]any); ok {
		out := make([]string, 0)
		for _, item := range rawMessages {
			message, ok := item.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, collectRoundLogTextParts(message["content"])...)
		}
		return out
	}
	if message, ok := payload["message"]; ok {
		return collectRoundLogTextParts(message)
	}
	return nil
}

func extractRoundLogResponseContent(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var builder strings.Builder
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		payload, ok := parseRoundLogJSON(data)
		if !ok {
			continue
		}
		rawChoices, ok := payload["choices"].([]any)
		if !ok {
			continue
		}
		for _, item := range rawChoices {
			choice, ok := item.(map[string]any)
			if !ok {
				continue
			}
			delta, ok := choice["delta"].(map[string]any)
			if !ok {
				continue
			}
			for _, part := range collectRoundLogTextParts(delta["content"]) {
				builder.WriteString(part)
			}
		}
	}
	return builder.String()
}

func extractRoundLogNestedCmdValue(value any) string {
	switch typed := value.(type) {
	case string:
		return extractRoundLogCLIGetContent(typed)
	case map[string]any:
		if cmd, ok := typed["cmd"].(string); ok && strings.TrimSpace(cmd) != "" {
			return strings.TrimSpace(cmd)
		}
		if content, ok := typed["content"]; ok {
			if nested := extractRoundLogNestedCmdValue(content); nested != "" {
				return nested
			}
		}
		if rawChoices, ok := typed["choices"].([]any); ok {
			for _, item := range rawChoices {
				if nested := extractRoundLogNestedCmdValue(item); nested != "" {
					return nested
				}
			}
		}
		if message, ok := typed["message"]; ok {
			if nested := extractRoundLogNestedCmdValue(message); nested != "" {
				return nested
			}
		}
	case []any:
		for _, item := range typed {
			if nested := extractRoundLogNestedCmdValue(item); nested != "" {
				return nested
			}
		}
	}
	return ""
}

func extractRoundLogCLIGetContent(content string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}
	if payload, ok := parseRoundLogJSON(trimmed); ok {
		if cmd, ok := payload["cmd"].(string); ok && strings.TrimSpace(cmd) != "" {
			return strings.TrimSpace(cmd)
		}
		if nested := extractRoundLogNestedCmdValue(payload); nested != "" {
			return nested
		}
		for _, item := range extractRoundLogMessageContents(trimmed) {
			if nested := extractRoundLogCLIGetContent(item); nested != "" {
				return nested
			}
		}
		return ""
	}
	return trimmed
}

func extractRoundLogCLIPubContent(content string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}
	if items := extractRoundLogMessageContents(trimmed); len(items) > 0 {
		return strings.Join(items, "\n")
	}
	if payload, ok := parseRoundLogJSON(trimmed); ok {
		if contentValue, ok := payload["content"]; ok {
			parts := collectRoundLogTextParts(contentValue)
			if len(parts) > 0 {
				return strings.Join(parts, "\n")
			}
		}
	}
	return trimmed
}

func extractRoundLogRequestContent(content string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}
	if items := extractRoundLogMessageContents(trimmed); len(items) > 0 {
		return strings.Join(items, "\n")
	}
	return trimmed
}

func formatRoundLogContent(logType int, content string) string {
	switch logType {
	case eventlog.TypeChatCompletionRequest:
		return extractRoundLogRequestContent(content)
	case eventlog.TypeChatCompletionResponse:
		return extractRoundLogResponseContent(content)
	case eventlog.TypeCLIGet:
		return extractRoundLogCLIGetContent(content)
	case eventlog.TypeCLIPub:
		return extractRoundLogCLIPubContent(content)
	default:
		return strings.TrimSpace(content)
	}
}

func mergeSSEContent(records []roundLogRecord) []roundLogRecord {
	if len(records) == 0 {
		return records
	}
	out := make([]roundLogRecord, 0, len(records))
	for _, item := range records {
		if item.LogType != eventlog.TypeChatCompletionResponse {
			out = append(out, item)
			continue
		}
		last := len(out) - 1
		if last >= 0 && out[last].LogType == eventlog.TypeChatCompletionResponse {
			out[last].Content += item.Content
			continue
		}
		out = append(out, item)
	}
	return out
}

func buildRoundMarkdown(records []roundLogRecord) string {
	var builder strings.Builder
	builder.WriteString("| 时间 | 类型 | 具体内容 |\n")
	builder.WriteString("| --- | --- | --- |\n")
	for _, item := range records {
		builder.WriteString("| ")
		builder.WriteString(markdownEscapeCell(formatRoundLogTime(item.CreatedAt)))
		builder.WriteString(" | ")
		builder.WriteString(markdownEscapeCell(item.TypeLabel))
		builder.WriteString(" | ")
		builder.WriteString(markdownEscapeCell(item.Content))
		builder.WriteString(" |\n")
	}
	return builder.String()
}

func resolveRoundLogAgentID(entries []eventlog.Entry) string {
	for idx := len(entries) - 1; idx >= 0; idx-- {
		if agentID := strings.TrimSpace(entries[idx].AgentID); agentID != "" {
			return agentID
		}
	}
	return ""
}

func exportRoundLog(p *ProxyServer, chatID string, opts roundLogOptions) (string, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return "", fmt.Errorf("chatId is required")
	}
	normalizedOpts, err := normalizeRoundLogOptions(opts)
	if err != nil {
		return "", err
	}

	logger, err := getEventLogger()
	if err != nil {
		return "", err
	}
	entries, err := logger.QueryAll("", chatID)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", fmt.Errorf("no log data found")
	}

	filteredEntries := filterRoundLogEntries(entries, normalizedOpts)
	if len(filteredEntries) == 0 {
		return "", fmt.Errorf("no log data found")
	}

	records := make([]roundLogRecord, 0, len(filteredEntries))
	for _, item := range filteredEntries {
		formattedContent := formatRoundLogContent(item.Type, item.Content)
		if item.Type == eventlog.TypeChatCompletionResponse && strings.TrimSpace(formattedContent) == "" {
			continue
		}
		records = append(records, roundLogRecord{
			ID:        item.ID,
			AgentID:   item.AgentID,
			ChatID:    item.ChatID,
			LogType:   item.Type,
			TypeLabel: buildRoundTypeLabel(item.Type),
			Content:   formattedContent,
			CreatedAt: item.CreatedAt,
		})
	}
	records = mergeSSEContent(records)

	exportAgentID := resolveRoundLogAgentID(filteredEntries)
	if exportAgentID == "" {
		exportAgentID = resolveRoundLogAgentID(entries)
	}
	if exportAgentID == "" {
		return "", fmt.Errorf("agent not found for chatId: %s", chatID)
	}
	workspace, err := p.getWorkspaceByAgentID(exportAgentID)
	if err != nil {
		return "", err
	}
	tmpDir := filepath.Join(workspace, "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return "", err
	}

	filename := fmt.Sprintf("%s_%s_%s.md",
		sanitizeLogRoundFilePart(exportAgentID),
		sanitizeLogRoundFilePart(chatID),
		roundLogTimestamp(),
	)
	path := filepath.Join(tmpDir, filename)
	if err := os.WriteFile(path, []byte(buildRoundMarkdown(records)), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func collectRoundGroups(entries []eventlog.Entry) [][]eventlog.Entry {
	if len(entries) == 0 {
		return nil
	}
	rounds := make([][]eventlog.Entry, 0)
	var current []eventlog.Entry
	for _, item := range entries {
		if item.Type == eventlog.TypeChatCompletionRequest {
			if len(current) > 0 {
				rounds = append(rounds, current)
			}
			current = []eventlog.Entry{item}
			continue
		}
		if len(current) == 0 {
			continue
		}
		current = append(current, item)
	}
	if len(current) > 0 {
		rounds = append(rounds, current)
	}
	return rounds
}

func isCompleteSSERound(entries []eventlog.Entry) bool {
	for _, item := range entries {
		if item.Type == eventlog.TypeChatCompletionResponse {
			return true
		}
	}
	return false
}

func latestCompleteSSERound(entries []eventlog.Entry) []eventlog.Entry {
	rounds := collectRoundGroups(entries)
	for idx := len(rounds) - 1; idx >= 0; idx-- {
		if isCompleteSSERound(rounds[idx]) {
			return rounds[idx]
		}
	}
	return nil
}

func countCLIGetInEntries(entries []eventlog.Entry) int {
	count := 0
	for _, item := range entries {
		if item.Type == eventlog.TypeCLIGet {
			count++
		}
	}
	return count
}

func querySkillStatus(chatID string, threshold int) (bool, error) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return false, fmt.Errorf("chatId is required")
	}
	if threshold <= 0 {
		threshold = 10
	}
	logger, err := getEventLogger()
	if err != nil {
		return false, err
	}
	entries, err := logger.QueryAll("", chatID)
	if err != nil {
		return false, err
	}
	if len(entries) == 0 {
		return false, nil
	}
	latestRound := latestCompleteSSERound(entries)
	if len(latestRound) == 0 {
		return false, nil
	}
	return countCLIGetInEntries(latestRound) >= threshold, nil
}

func (p *ProxyServer) HandleLogSkill(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	chatID := strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("chatId"), r.URL.Query().Get("chat")))
	roundStr := strings.TrimSpace(r.URL.Query().Get("round"))
	round := 0
	var err error
	if roundStr != "" {
		round, err = strconv.Atoi(roundStr)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": "round must be a positive integer"})
			return
		}
	}
	opts, err := normalizeRoundLogOptions(roundLogOptions{
		Round: round,
		Start: r.URL.Query().Get("start"),
		Close: r.URL.Query().Get("close"),
	})
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}

	path, err := exportRoundLog(p, chatID, opts)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	sizeK, err := fileSizeK(path)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"status": 0, "path": path, "sizeK": sizeK})
}

func (p *ProxyServer) HandleLogSkillStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	chatID := strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("chatId"), r.URL.Query().Get("chat")))
	round := resolveProxySkillExtractRound()
	if roundStr := strings.TrimSpace(r.URL.Query().Get("round")); roundStr != "" {
		value, err := strconv.Atoi(roundStr)
		if err != nil || value <= 0 {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": "round must be a positive integer"})
			return
		}
		round = value
	}
	hasSkill, err := querySkillStatus(chatID, round)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":    0,
		"agentId":   agentID,
		"chatId":    chatID,
		"round":     round,
		"hasSkill":  hasSkill,
		"hasCLIPub": hasSkill,
		"source":    "db",
	})
}

func (p *ProxyServer) HandleChatSessionLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := strings.TrimSpace(r.URL.Query().Get("agentId"))
	chatID := strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("chatId"), r.URL.Query().Get("chat")))
	if chatID == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": "chatId is required"})
		return
	}
	limit, err := normalizeChatSessionLogLimit(r.URL.Query().Get("limit"))
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	startValue, closeValue, err := normalizeChatSessionLogRange(r.URL.Query().Get("start"), r.URL.Query().Get("close"))
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	logger, err := getEventLogger()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	entries, err := logger.QueryAll("", chatID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 1, "content": err.Error()})
		return
	}
	records := buildChatSessionLogRecords(filterChatSessionLogEntries(entries, startValue, closeValue), limit)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":   0,
		"agent_id": agentID,
		"chat_id":  chatID,
		"limit":    limit,
		"count":    len(records),
		"records":  records,
	})
}

func cronBuildExpr(cycle int, t time.Time) string {
	min := t.Minute()
	hour := t.Hour()
	switch cycle {
	case 0:
		return fmt.Sprintf("0 %d %d %d %d ? %d", min, hour, t.Day(), t.Month(), t.Year())
	case 1:
		return fmt.Sprintf("0 %d %d * * 1-5", min, hour)
	case 2:
		return fmt.Sprintf("0 %d %d * * ?", min, hour)
	case 3:
		return fmt.Sprintf("%d * * * *", min)
	case 4:
		return "*/15 * * * *"
	case 5:
		return "*/30 * * * *"
	}
	return ""
}

func cronCycleInterval(cycle int) time.Duration {
	switch cycle {
	case 3:
		return time.Hour
	case 4:
		return 15 * time.Minute
	case 5:
		return 30 * time.Minute
	default:
		return 0
	}
}

// validateProxyCronCreateSchedule keeps the cycle, rawTime and cron fields
// mutually exclusive so persisted tasks have one unambiguous schedule.
func validateProxyCronCreateSchedule(cycle int, rawTime, cronExpr string) (time.Time, error) {
	rawTime = strings.TrimSpace(rawTime)
	cronExpr = strings.TrimSpace(cronExpr)
	if cycle == -1 {
		if rawTime != "" {
			return time.Time{}, fmt.Errorf("custom cron must not include rawTime")
		}
		if cronExpr == "" {
			return time.Time{}, fmt.Errorf("custom cron expression is required")
		}
		parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
		if _, err := parser.Parse(strings.ReplaceAll(cronExpr, "?", "*")); err != nil {
			return time.Time{}, fmt.Errorf("invalid custom cron expression: %w", err)
		}
		return time.Time{}, nil
	}
	if cycle < 0 || cycle > 5 {
		return time.Time{}, fmt.Errorf("cycle must be one of -1,0,1,2,3,4,5")
	}
	if cronExpr != "" {
		return time.Time{}, fmt.Errorf("built-in cycle must not include cron")
	}
	if rawTime == "" {
		return time.Time{}, fmt.Errorf("rawTime is required for built-in cycle")
	}
	execAt, err := time.ParseInLocation("2006-01-02 15:04", rawTime, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time: %w", err)
	}
	return execAt, nil
}

type cronCreateRequest struct {
	Content           string `json:"content"`
	Model             string `json:"model"`
	Thinking          bool   `json:"thinking"`
	ReasoningEffort   string `json:"reasoning_effort"`
	CapabilityEnabled bool   `json:"capability_enabled"`
	CapabilityLevel   string `json:"capability_level"`
	Verify            bool   `json:"verify"`
	RouterDisable     bool   `json:"router_disable"`
	RawTime           string `json:"rawTime"`
	Cycle             int    `json:"cycle"`
	Cron              string `json:"cron"`
	ChatID            string `json:"chatId"`
	Type              string `json:"type"`
	ResponseSchema    string `json:"responseSchema"`
}

func (r *cronCreateRequest) UnmarshalJSON(data []byte) error {
	type rawCronCreateRequest struct {
		Content           string `json:"content"`
		Model             string `json:"model"`
		Thinking          bool   `json:"thinking"`
		ReasoningEffort   string `json:"reasoning_effort"`
		CapabilityEnabled bool   `json:"capability_enabled"`
		CapabilityLevel   string `json:"capability_level"`
		Verify            bool   `json:"verify"`
		RouterDisable     *bool  `json:"router_disable"`
		RawTime           string `json:"rawTime"`
		Cycle             int    `json:"cycle"`
		Cron              string `json:"cron"`
		ChatID            string `json:"chatId"`
		Type              string `json:"type"`
		ResponseSchema    string `json:"responseSchema"`
	}

	var raw rawCronCreateRequest
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	r.Content = raw.Content
	r.Model = raw.Model
	r.Thinking = raw.Thinking
	r.ReasoningEffort = normalizeReasoningEffort(raw.ReasoningEffort)
	r.CapabilityEnabled = raw.CapabilityEnabled
	r.CapabilityLevel = normalizeCapabilityLevel(raw.CapabilityLevel)
	r.Verify = raw.Verify
	r.RawTime = raw.RawTime
	r.Cycle = raw.Cycle
	r.Cron = raw.Cron
	r.ChatID = raw.ChatID
	r.Type = raw.Type
	r.ResponseSchema = raw.ResponseSchema
	r.RouterDisable = true
	if raw.RouterDisable != nil {
		r.RouterDisable = *raw.RouterDisable
	}
	return nil
}

func normalizeReasoningEffort(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "low", "medium", "high":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "medium"
	}
}

func normalizeCapabilityLevel(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "fast", "base", "deep":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "base"
	}
}

func createCronTask(agentID string, req cronCreateRequest) (map[string]interface{}, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil, fmt.Errorf("agentId is required")
	}
	req.Model = strings.TrimSpace(req.Model)
	req.Content = strings.TrimSpace(req.Content)
	req.Cron = strings.TrimSpace(req.Cron)
	req.RawTime = strings.TrimSpace(req.RawTime)
	req.ChatID = strings.TrimSpace(req.ChatID)
	req.Type = sharedutil.NormalizeTaskType(req.Type)
	req.ResponseSchema = strings.TrimSpace(req.ResponseSchema)
	req.ReasoningEffort = normalizeReasoningEffort(req.ReasoningEffort)
	req.CapabilityLevel = normalizeCapabilityLevel(req.CapabilityLevel)
	if req.Model == "" {
		return nil, fmt.Errorf("model is required")
	}
	if req.Content == "" {
		return nil, fmt.Errorf("content is required")
	}

	db, err := getDataDB()
	if err != nil {
		return nil, fmt.Errorf("db error: %w", err)
	}
	if err := validateRegisteredModel(db, req.Model); err != nil {
		return nil, err
	}

	var cronExpr string
	var rawTime string
	thinkInt := 0
	verifyInt := 0
	routerDisableInt := 0
	if req.Thinking {
		thinkInt = 1
	}
	if req.Verify {
		verifyInt = 1
	}
	if req.RouterDisable {
		routerDisableInt = 1
	}

	execAt, err := validateProxyCronCreateSchedule(req.Cycle, req.RawTime, req.Cron)
	if err != nil {
		return nil, err
	}
	if req.Cycle == -1 {
		cronExpr = req.Cron
		rawTime = ""
	} else {
		cronExpr = cronBuildExpr(req.Cycle, execAt)
		rawTime = req.RawTime
	}

	res, err := db.Exec(`INSERT INTO task_meta (cycle, raw_time, agent_id, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, cron, content, response_schema, chat_id, task_type) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		req.Cycle, rawTime, agentID, req.Model, thinkInt, req.ReasoningEffort, boolToInt(req.CapabilityEnabled), req.CapabilityLevel, verifyInt, routerDisableInt, cronExpr, req.Content, req.ResponseSchema, req.ChatID, req.Type)
	if err != nil {
		return nil, fmt.Errorf("insert error: %w", err)
	}
	metaID, _ := res.LastInsertId()
	appendCronMetaLog(db, cronMetaLogEntry{
		MetaID:            int(metaID),
		AgentID:           agentID,
		ChatID:            req.ChatID,
		TaskType:          req.Type,
		Action:            "insert",
		Cycle:             req.Cycle,
		RawTime:           rawTime,
		Model:             req.Model,
		Thinking:          req.Thinking,
		CapabilityEnabled: req.CapabilityEnabled,
		CapabilityLevel:   req.CapabilityLevel,
		Verify:            req.Verify,
		RouterDisable:     req.RouterDisable,
		Cron:              cronExpr,
		Content:           req.Content,
		ResponseSchema:    req.ResponseSchema,
		CreatedAt:         cronLogTimestamp(),
	})

	if req.Cycle >= 0 && req.Cycle <= 2 && rawTime != "" {
		t, _ := time.ParseInLocation("2006-01-02 15:04", rawTime, time.Local)
		detailRes, _ := db.Exec(`INSERT OR IGNORE INTO task_detail (meta_id, exec_time, agent_id, chat_id, task_type, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, content, response_schema, started) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)`,
			metaID, t.Unix(), agentID, req.ChatID, req.Type, req.Model, thinkInt, req.ReasoningEffort, boolToInt(req.CapabilityEnabled), req.CapabilityLevel, verifyInt, routerDisableInt, req.Content, req.ResponseSchema)
		if detailRes != nil {
			if n, _ := detailRes.RowsAffected(); n > 0 {
				if detailID, err := detailRes.LastInsertId(); err == nil {
					appendCronDetailLog(db, cronDetailLogEntry{DetailID: int(detailID), MetaID: int(metaID), AgentID: agentID, ChatID: req.ChatID, TaskType: req.Type, Action: "insert", ExecTime: t.Unix(), Model: req.Model, Thinking: req.Thinking, CapabilityEnabled: req.CapabilityEnabled, CapabilityLevel: req.CapabilityLevel, Verify: req.Verify, RouterDisable: req.RouterDisable, Content: req.Content, ResponseSchema: req.ResponseSchema, Started: 0, OccurredAt: cronLogTimestamp()})
				}
			}
		}
		if req.Cycle == 1 || req.Cycle == 2 {
			end := t.Add(5 * 24 * time.Hour)
			day := t.AddDate(0, 0, 1)
			for !day.After(end) {
				if req.Cycle == 2 || (day.Weekday() >= time.Monday && day.Weekday() <= time.Friday) {
					detailRes, _ := db.Exec(`INSERT OR IGNORE INTO task_detail (meta_id, exec_time, agent_id, chat_id, task_type, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, content, response_schema, started) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)`,
						metaID, day.Unix(), agentID, req.ChatID, req.Type, req.Model, thinkInt, req.ReasoningEffort, boolToInt(req.CapabilityEnabled), req.CapabilityLevel, verifyInt, routerDisableInt, req.Content, req.ResponseSchema)
					if detailRes != nil {
						if n, _ := detailRes.RowsAffected(); n > 0 {
							if detailID, err := detailRes.LastInsertId(); err == nil {
								appendCronDetailLog(db, cronDetailLogEntry{DetailID: int(detailID), MetaID: int(metaID), AgentID: agentID, ChatID: req.ChatID, TaskType: req.Type, Action: "insert", ExecTime: day.Unix(), Model: req.Model, Thinking: req.Thinking, CapabilityEnabled: req.CapabilityEnabled, CapabilityLevel: req.CapabilityLevel, Verify: req.Verify, RouterDisable: req.RouterDisable, Content: req.Content, ResponseSchema: req.ResponseSchema, Started: 0, OccurredAt: cronLogTimestamp()})
							}
						}
					}
				}
				day = day.AddDate(0, 0, 1)
			}
		}
	}

	if req.Cycle >= 3 && req.Cycle <= 5 {
		interval := cronCycleInterval(req.Cycle)
		start, _ := time.ParseInLocation("2006-01-02 15:04", rawTime, time.Local)
		end := start.Add(5 * 24 * time.Hour)
		tick := start
		for !tick.After(end) {
			detailRes, _ := db.Exec(`INSERT OR IGNORE INTO task_detail (meta_id, exec_time, agent_id, chat_id, task_type, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, content, response_schema, started) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)`,
				metaID, tick.Unix(), agentID, req.ChatID, req.Type, req.Model, thinkInt, req.ReasoningEffort, boolToInt(req.CapabilityEnabled), req.CapabilityLevel, verifyInt, routerDisableInt, req.Content, req.ResponseSchema)
			if detailRes != nil {
				if n, _ := detailRes.RowsAffected(); n > 0 {
					if detailID, err := detailRes.LastInsertId(); err == nil {
						appendCronDetailLog(db, cronDetailLogEntry{DetailID: int(detailID), MetaID: int(metaID), AgentID: agentID, ChatID: req.ChatID, TaskType: req.Type, Action: "insert", ExecTime: tick.Unix(), Model: req.Model, Thinking: req.Thinking, CapabilityEnabled: req.CapabilityEnabled, CapabilityLevel: req.CapabilityLevel, Verify: req.Verify, RouterDisable: req.RouterDisable, Content: req.Content, ResponseSchema: req.ResponseSchema, Started: 0, OccurredAt: cronLogTimestamp()})
					}
				}
			}
			tick = tick.Add(interval)
		}
	}

	return map[string]interface{}{"status": 0, "id": metaID, "cron": cronExpr, "agentId": agentID, "type": req.Type}, nil
}

// ═══════════════════════════════════════════════════════════════════════════
// Active connection manager (AgentId+Chat dimension)
// ═══════════════════════════════════════════════════════════════════════════

type chatMsg struct {
	role         string // Q, A, X
	content      string
	responseType string
}

type activeConn struct {
	cancel  context.CancelFunc
	ch      chan chatMsg
	agentID string
	chatID  string
}

var (
	connMu  sync.Mutex
	connMap = make(map[string]*activeConn) // key: chatId
)

func connKey(chatID string) string { return strings.TrimSpace(chatID) }

const (
	chatTypePageSession   = "page_session"
	chatTypeScheduledTask = "scheduled_task"
)

func initChatTable(db *sql.DB) {
	db.Exec(`CREATE TABLE IF NOT EXISTS chat_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		agent_id TEXT NOT NULL,
		chat_id TEXT NOT NULL,
		chat_type TEXT NOT NULL DEFAULT 'page_session',
		role TEXT NOT NULL,
		response_type TEXT NOT NULL DEFAULT 'normal',
		content TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_chat_agent_chat ON chat_log(agent_id, chat_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_chat_agent_chat_time ON chat_log(agent_id, chat_id, created_at)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_chat_chat_time_id ON chat_log(chat_id, created_at, id)`)
	ensureChatRecoveryIndexes(db)
	initCmdLogTable(db)
}

func ensureChatRecoveryIndexes(db *sql.DB) {
	if db == nil {
		return
	}
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_chat_recovery_latest ON chat_log(chat_type, role, response_type, chat_id, created_at DESC, id DESC)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_chat_recovery_order ON chat_log(chat_type, role, response_type, created_at DESC, id DESC, chat_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_chat_recovery_prompt ON chat_log(chat_id, role, created_at DESC, id DESC)`)
}

func appendEventLog(agentID, chatID, content string, logType int, createdAt string) {
	logger, err := getEventLogger()
	if err != nil {
		return
	}
	logger.Append(eventlog.Entry{
		AgentID:   agentID,
		ChatID:    chatID,
		Content:   content,
		Type:      logType,
		CreatedAt: createdAt,
	})
}

func normalizeChatType(chatType string) string {
	switch strings.TrimSpace(strings.ToLower(chatType)) {
	case "", "user", "chat", "session", "page", "page_chat", "page_session":
		return chatTypePageSession
	case "cron", "task", "scheduled", "schedule", "scheduled_task":
		return chatTypeScheduledTask
	default:
		return chatType
	}
}

func normalizeResponseType(responseType string) string {
	switch strings.TrimSpace(strings.ToLower(responseType)) {
	case "abnormal", "error", "failed":
		return "abnormal"
	default:
		return "normal"
	}
}

func detectResponseType(content string) string {
	for _, payload := range extractResponsePayloads(content) {
		if responsePayloadIsAbnormal(payload) {
			return "abnormal"
		}
	}
	return "normal"
}

func buildSSEStreamInterruptedContent(err error) string {
	return "连接已中断，请重试"
}

func queueSSEStreamInterruptedLog(ch chan chatMsg, err error) bool {
	if ch == nil || err == nil {
		return false
	}
	log.Printf("SSE stream interrupted: %v", err)
	ch <- chatMsg{
		role:         "A",
		responseType: "abnormal",
		content:      buildSSEStreamInterruptedContent(err),
	}
	return true
}

func sseEventHasDoneMarker(event string) bool {
	for _, line := range strings.Split(event, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "data:") {
			continue
		}
		if strings.TrimSpace(strings.TrimPrefix(trimmed, "data:")) == "[DONE]" {
			return true
		}
	}
	return false
}

func extractResponsePayloads(content string) []string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return []string{trimmed}
	}

	lines := strings.Split(content, "\n")
	payloads := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		payloads = append(payloads, payload)
	}
	return payloads
}

func responsePayloadIsAbnormal(payload string) bool {
	var raw interface{}
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		return false
	}
	return responseValueIsAbnormal(raw)
}

func responseValueIsAbnormal(raw interface{}) bool {
	switch value := raw.(type) {
	case map[string]interface{}:
		if code, ok := parseResponseStatusCode(value["code"]); ok && (code < 200 || code >= 300) {
			return true
		}
		if reason, ok := value["finish_reason"].(string); ok && strings.EqualFold(strings.TrimSpace(reason), "error") {
			return true
		}
		if nested, ok := value["error"]; ok && responseValueIsAbnormal(nested) {
			return true
		}
		if choices, ok := value["choices"].([]interface{}); ok {
			for _, choice := range choices {
				if responseValueIsAbnormal(choice) {
					return true
				}
			}
		}
	case []interface{}:
		for _, item := range value {
			if responseValueIsAbnormal(item) {
				return true
			}
		}
	}
	return false
}

func parseResponseStatusCode(raw interface{}) (int, bool) {
	switch value := raw.(type) {
	case int:
		return value, true
	case int32:
		return int(value), true
	case int64:
		return int(value), true
	case float32:
		return int(value), true
	case float64:
		return int(value), true
	case string:
		code, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0, false
		}
		return code, true
	default:
		return 0, false
	}
}

func splitCompleteSSEEvents(buf *[]byte) []string {
	data := *buf
	var events []string
	for {
		end := bytes.Index(data, []byte("\n\n"))
		delimLen := 2
		if end < 0 {
			end = bytes.Index(data, []byte("\r\n\r\n"))
			delimLen = 4
		}
		if end < 0 {
			break
		}
		eventBytes := data[:end+delimLen]
		if len(eventBytes) > 0 {
			events = append(events, string(eventBytes))
		}
		data = data[end+delimLen:]
	}
	*buf = data
	return events
}

func flushTrailingSSEBytes(buf *[]byte) []string {
	if len(*buf) == 0 {
		return nil
	}
	if !utf8.Valid(*buf) {
		return nil
	}
	event := string(*buf)
	*buf = (*buf)[:0]
	return []string{event}
}

func appendChatLog(agentID, chatID, chatType, role, responseType, content string) {
	db, err := getDataDB()
	if err != nil {
		return
	}
	initChatTable(db)
	createdAt := time.Now().Format("2006-01-02T15:04:05.000")
	db.Exec(`INSERT INTO chat_log (agent_id, chat_id, chat_type, role, response_type, content, created_at) VALUES (?,?,?,?,?,?,?)`,
		agentID, chatID, normalizeChatType(chatType), role, normalizeResponseType(responseType), content, createdAt)
	switch role {
	case "Q":
		appendEventLog(agentID, chatID, content, eventlog.TypeChatCompletionRequest, createdAt)
	case "A":
		appendEventLog(agentID, chatID, content, eventlog.TypeChatCompletionResponse, createdAt)
	}
}

func buildConnectRequestTaskContent(reqs []connectsvc.Request) string {
	parts := make([]string, 0, len(reqs))
	for _, req := range reqs {
		requestText := strings.TrimSpace(req.Request)
		artifactOnly := requestText == "[image]" || requestText == "[file]"
		if requestText != "" && !artifactOnly {
			parts = append(parts, requestText)
		}
		for _, artifact := range strings.Split(strings.TrimSpace(req.Artifacts), ",") {
			artifact = strings.TrimSpace(artifact)
			if artifact == "" {
				continue
			}
			label := "[file]"
			lower := strings.ToLower(artifact)
			switch {
			case strings.HasPrefix(requestText, "[image]"):
				label = "[image]"
			case strings.HasPrefix(requestText, "[file]"):
				label = "[file]"
			case strings.HasSuffix(lower, ".png"), strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"), strings.HasSuffix(lower, ".gif"), strings.HasSuffix(lower, ".webp"), strings.HasSuffix(lower, ".bmp"), strings.HasSuffix(lower, ".svg"):
				label = "[image]"
			}
			parts = append(parts, label+artifact)
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func buildConnectRequestTextContent(reqs []connectsvc.Request) string {
	parts := make([]string, 0, len(reqs))
	for _, req := range reqs {
		requestText := strings.TrimSpace(req.Request)
		if requestText == "" || requestText == "[image]" || requestText == "[file]" {
			continue
		}
		parts = append(parts, requestText)
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func lastConnectRequest(reqs []connectsvc.Request) *connectsvc.Request {
	return connectsvc.LastRequest(reqs)
}

func lastConnectRequestID(reqs []connectsvc.Request) string {
	return connectsvc.LastRequestID(reqs)
}

func lastMetaRefID(metaRef string) string {
	return connectsvc.LastMetaRefID(metaRef)
}

func findConnectRequestByID(svc *connectsvc.Service, name string, requestID int) (*connectsvc.Request, error) {
	return connectsvc.FindRequestByID(svc, name, requestID)
}

func connectRequestCreatedAt(req connectsvc.Request) (time.Time, error) {
	return connectsvc.RequestCreatedAt(req)
}

func oldestConnectRequestTime(reqs []connectsvc.Request) (time.Time, error) {
	return connectsvc.OldestRequestTime(reqs)
}

func createImmediateCronTaskFromConnect(db *sql.DB, meta *connectsvc.Meta, reqs []connectsvc.Request, started int) (dueTask, string, error) {
	if db == nil {
		return dueTask{}, "", fmt.Errorf("db is required")
	}
	result, err := connectsvc.CreateImmediateCronTask(meta, reqs, started, func(items []connectsvc.Request) string {
		return buildConnectRequestTaskContent(items)
	}, connectsvc.ImmediateCronTaskPersistence{
		InsertMeta: func(seed *connectsvc.ImmediateCronTaskSeed) (int, error) {
			taskType := sharedutil.NormalizeTaskType(seed.TaskType)
			res, err := db.Exec(`INSERT INTO task_meta (cycle, raw_time, agent_id, chat_id, task_type, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, cron, content, response_schema) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				0, seed.RawTime, seed.AgentID, seed.ChatID, taskType, seed.Model, boolToInt(seed.Thinking), seed.ReasoningEffort, boolToInt(seed.CapabilityEnabled), normalizeCapabilityLevel(seed.CapabilityLevel), boolToInt(seed.Verify), boolToInt(seed.RouterDisable), "", seed.Content, seed.ResponseSchema)
			if err != nil {
				return 0, err
			}
			id, _ := res.LastInsertId()
			return int(id), nil
		},
		AppendMetaLog: func(metaID int, seed *connectsvc.ImmediateCronTaskSeed) {
			appendCronMetaLog(db, cronMetaLogEntry{
				MetaID:            metaID,
				AgentID:           seed.AgentID,
				ChatID:            seed.ChatID,
				TaskType:          sharedutil.NormalizeTaskType(seed.TaskType),
				Action:            "insert",
				Cycle:             0,
				RawTime:           seed.RawTime,
				Model:             seed.Model,
				Thinking:          seed.Thinking,
				CapabilityEnabled: seed.CapabilityEnabled,
				CapabilityLevel:   normalizeCapabilityLevel(seed.CapabilityLevel),
				Verify:            seed.Verify,
				RouterDisable:     seed.RouterDisable,
				Cron:              "",
				Content:           seed.Content,
				ResponseSchema:    seed.ResponseSchema,
				CreatedAt:         cronLogTimestamp(),
			})
		},
		InsertDetail: func(metaID int, chatID string, seed *connectsvc.ImmediateCronTaskSeed) (int, error) {
			taskType := sharedutil.NormalizeTaskType(seed.TaskType)
			res, err := db.Exec(`INSERT OR IGNORE INTO task_detail (meta_id, exec_time, agent_id, chat_id, meta_ref, task_type, model, thinking, reasoning_effort, capability_enabled, capability_level, verify, router_disable, content, response_schema, started) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				metaID, seed.ExecTime, seed.AgentID, chatID, seed.MetaRef, taskType, seed.Model, boolToInt(seed.Thinking), seed.ReasoningEffort, boolToInt(seed.CapabilityEnabled), normalizeCapabilityLevel(seed.CapabilityLevel), boolToInt(seed.Verify), boolToInt(seed.RouterDisable), seed.Content, seed.ResponseSchema, seed.Started)
			if err != nil {
				return 0, err
			}
			id, _ := res.LastInsertId()
			return int(id), nil
		},
		AppendDetailLog: func(detailID, metaID int, chatID string, seed *connectsvc.ImmediateCronTaskSeed) {
			appendCronDetailLog(db, cronDetailLogEntry{
				DetailID:          detailID,
				MetaID:            metaID,
				AgentID:           seed.AgentID,
				ChatID:            chatID,
				TaskType:          sharedutil.NormalizeTaskType(seed.TaskType),
				Action:            "insert",
				ExecTime:          seed.ExecTime,
				Model:             seed.Model,
				Thinking:          seed.Thinking,
				CapabilityEnabled: seed.CapabilityEnabled,
				CapabilityLevel:   normalizeCapabilityLevel(seed.CapabilityLevel),
				Verify:            seed.Verify,
				RouterDisable:     seed.RouterDisable,
				Content:           seed.Content,
				ResponseSchema:    seed.ResponseSchema,
				Started:           seed.Started,
				OccurredAt:        cronLogTimestamp(),
			})
		},
	})
	if err != nil || result == nil {
		return dueTask{}, "", err
	}
	return dueTask{
		ID:                result.DetailID,
		MetaID:            result.MetaID,
		ExecTime:          result.Task.ExecTime,
		AgentID:           result.Task.AgentID,
		ChatID:            result.ChatID,
		MetaRef:           result.Task.MetaRef,
		TaskType:          sharedutil.NormalizeTaskType(result.Task.TaskType),
		Model:             result.Task.Model,
		Thinking:          result.Task.Thinking,
		CapabilityEnabled: result.Task.CapabilityEnabled,
		CapabilityLevel:   normalizeCapabilityLevel(result.Task.CapabilityLevel),
		Verify:            result.Task.Verify,
		RouterDisable:     result.Task.RouterDisable,
		Content:           result.Task.Content,
		ResponseSchema:    result.Task.ResponseSchema,
	}, result.Task.LastRequestID, nil
}

var runConnectListMeta = func() ([]connectMetaConfigListItem, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve proxy executable: %w", err)
	}
	if strings.HasSuffix(strings.TrimSpace(exe), ".test") {
		svc, err := connectsvc.NewService(connectsvc.Options{
			DBPath:   "data",
			AgentDir: resolveDefaultAgentDirArg(),
			CacheTTL: 10 * time.Second,
		})
		if err != nil {
			return nil, err
		}
		defer svc.Close()
		items, err := svc.ListMetaConfig(false)
		if err != nil {
			return nil, err
		}
		out := make([]connectMetaConfigListItem, 0, len(items))
		for _, item := range items {
			out = append(out, connectMetaConfigListItem{
				Key:      item.Key,
				Name:     item.Name,
				Callback: item.Callback,
			})
		}
		return out, nil
	}
	cmd := exec.Command(exe, "connect", "meta-list", "--db", "data", "--agent-dir", resolveDefaultAgentDirArg())
	output, err := cmd.CombinedOutput()
	if err != nil {
		if len(output) == 0 {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	var items []connectMetaConfigListItem
	if err := json.Unmarshal(output, &items); err != nil {
		return nil, fmt.Errorf("decode proxy connect meta-list output: %w", err)
	}
	return items, nil
}

func listConnectPluginCallbacks() (map[string]string, error) {
	return connectsvc.ListPluginCallbacks(runConnectListMeta, sharedutil.NormalizeTaskType)
}

func connectMetaRuntimeKey(meta connectsvc.Meta) string {
	return connectsvc.PluginRuntimeKey(meta, sharedutil.NormalizeTaskType)
}

func resolveConnectPluginCallback(callbacks map[string]string, pluginName string) (string, error) {
	return connectsvc.ResolvePluginRuntimeCallback(callbacks, pluginName, sharedutil.NormalizeTaskType)
}

func runConnectPluginAction(callbackPath, action string, flags map[string]string) error {
	return connectsvc.RunPluginCallbackAction(callbackPath, action, flags)
}

var runConnectPluginInit = func(callbackPath string, flags map[string]string) error {
	return runConnectPluginAction(callbackPath, "init", flags)
}

var runConnectPluginSend = func(callbackPath string, flags map[string]string) error {
	if flags != nil {
		cloned := make(map[string]string, len(flags))
		for k, v := range flags {
			cloned[k] = v
		}
		cloned["content"] = connectsvc.NormalizePluginReplyContent(flags["content"])
		flags = cloned
	}
	return runConnectPluginAction(callbackPath, "send", flags)
}

func notifyConnectPluginStarted(callbacks map[string]string, meta connectsvc.Meta, request connectsvc.Request, reply string) error {
	return connectsvc.NotifyPluginStarted(callbacks, meta, request, reply, connectsvc.PluginCallbackRuntimeOptions{
		ListMeta:     runConnectListMeta,
		NormalizeKey: sharedutil.NormalizeTaskType,
		ResolveConnectBin: func() string {
			return resolveExecutablePath(os.Args[0])
		},
		Init:   runConnectPluginInit,
		Logger: log.Printf,
	})
}

func extractSSEAssistantText(payload []byte) string {
	return trimLeadingSSETextPunctuation(connectsvc.ExtractSSEAssistantText(payload))
}

func normalizePluginReplyContent(raw string) string {
	return connectsvc.NormalizePluginReplyContent(raw)
}

func trimLeadingSSETextPunctuation(text string) string {
	return strings.TrimLeft(strings.TrimSpace(text), "。.,，")
}

func notifyCompletedConnectTasks(p *ProxyServer, db *sql.DB, svc *connectsvc.Service, callbacks map[string]string) {
	if p == nil || db == nil || svc == nil {
		return
	}
	connectsvc.DispatchCompletedPluginReplies(callbacks, db, svc, sharedutil.DefaultTaskType, time.Now().Add(-24*time.Hour).Unix(), func(detailID int) error {
		_, err := db.Exec(`UPDATE task_detail SET replied_at = ?, reply_state = 'sent' WHERE id = ? AND reply_state = 'sending'`, time.Now().Format(time.RFC3339), detailID)
		return err
	}, connectsvc.PluginCallbackRuntimeOptions{
		ListMeta:     runConnectListMeta,
		NormalizeKey: sharedutil.NormalizeTaskType,
		ResolveConnectBin: func() string {
			return resolveExecutablePath(os.Args[0])
		},
		Send:   runConnectPluginSend,
		Logger: log.Printf,
	})
}

func syncConnectPendingRequests(p *ProxyServer) {
	svc, err := p.newConnectService()
	if err != nil {
		log.Printf("[connect-cron] init service failed: %v", err)
		return
	}
	defer svc.Close()

	db, err := getDataDB()
	if err != nil {
		log.Printf("[connect-cron] open db failed: %v", err)
		return
	}

	callbacks, err := listConnectPluginCallbacks()
	if err != nil {
		log.Printf("[connect-cron] list meta config failed: %v", err)
		callbacks = map[string]string{}
	}
	policy := connectsvc.PendingRequestPolicy{
		MinNotifyAge:       0,
		ExpireAge:          20 * time.Minute,
		PendingDetailState: 1,
		ExpiredDetailState: 2,
	}
	connectsvc.SyncPendingPluginRuntime(callbacks, connectsvc.PendingPluginRuntimeOptions{
		Service:          svc,
		QueryDB:          db,
		Logger:           log.Printf,
		BuildTextContent: buildConnectRequestTextContent,
		DecidePlan: func(meta connectsvc.Meta, reqs []connectsvc.Request, now time.Time, textContent string) (*connectsvc.PendingRequestPlan, error) {
			return connectsvc.DecidePendingPluginPlan(meta, reqs, now, textContent, policy)
		},
		CreateTask: func(meta *connectsvc.Meta, reqs []connectsvc.Request, detailStarted int) (any, string, error) {
			return createImmediateCronTaskFromConnect(db, meta, reqs, detailStarted)
		},
		AfterCreate: func(meta connectsvc.Meta, selected []connectsvc.Request, plan connectsvc.PendingRequestPlan, created any) error {
			if !plan.Notify {
				return nil
			}
			task, ok := created.(dueTask)
			if !ok {
				return nil
			}
			if task.ID > 0 {
				runDueTask(p, db, task, true)
			}
			return nil
		},
		NotifyStarted: func(callbacks map[string]string, meta connectsvc.Meta, request connectsvc.Request) error {
			if sharedutil.NormalizeTaskType(firstNonEmpty(meta.Key, meta.Name)) == "feishu" {
				return nil
			}
			return notifyConnectPluginStarted(callbacks, meta, request, p.AutoReply)
		},
		DispatchCompletedReplies: func(callbacks map[string]string, svc *connectsvc.Service) {
			notifyCompletedConnectTasks(p, db, svc, callbacks)
		},
	})
}

func lookupTokenByModel(db *sql.DB, model string) (string, error) {
	model = sharedutil.NormalizeTokenModelName(model)
	if model == "" {
		return "", nil
	}
	cfg, err := lookupTokenConfigByModel(db, model)
	if err != nil {
		return "", err
	}
	return cfg.Token, nil
}

type dueTask struct {
	ID                int
	MetaID            int
	ExecTime          int64
	AgentID           string
	ChatID            string
	MetaRef           string
	TaskType          string
	Model             string
	Thinking          bool
	ReasoningEffort   string
	CapabilityEnabled bool
	CapabilityLevel   string
	Verify            bool
	RouterDisable     bool
	Content           string
	ResponseSchema    string
}

// setDeviceIDHeader preserves the public Header spelling expected by upstream.
// Header.Set canonicalizes this as Deviceid, which does not retain camel case.
func setDeviceIDHeader(req *http.Request, deviceID string) {
	req.Header["DeviceId"] = []string{deviceID}
}

func injectProxyDeviceIDMetadata(p *ProxyServer, metaMap map[string]interface{}) {
	if p == nil || metaMap == nil {
		return
	}
	if deviceID := strings.TrimSpace(p.currentDeviceID()); deviceID != "" {
		metaMap["deviceId"] = deviceID
	}
}

func runDueTask(p *ProxyServer, db *sql.DB, task dueTask, alreadyStarted bool) bool {
	if p == nil || db == nil {
		return false
	}
	if strings.TrimSpace(p.currentHost()) == "" || p.Client == nil {
		return false
	}

	task.TaskType = sharedutil.NormalizeTaskType(task.TaskType)
	if !agentExists(p.AgentDir, p.currentDeviceID(), task.AgentID, p.CacheTTL) {
		appendCronDetailLog(db, cronDetailLogEntry{
			DetailID:   task.ID,
			MetaID:     task.MetaID,
			AgentID:    task.AgentID,
			ChatID:     task.ChatID,
			TaskType:   task.TaskType,
			Action:     "skip_deleted_agent",
			ExecTime:   task.ExecTime,
			Model:      task.Model,
			Thinking:   task.Thinking,
			Verify:     task.Verify,
			Content:    task.Content,
			Started:    boolToInt(alreadyStarted),
			OccurredAt: cronLogTimestamp(),
		})
		return false
	}
	if err := validateRegisteredModel(db, task.Model); err != nil {
		appendCronDetailLog(db, cronDetailLogEntry{
			DetailID:   task.ID,
			MetaID:     task.MetaID,
			AgentID:    task.AgentID,
			ChatID:     task.ChatID,
			TaskType:   task.TaskType,
			Action:     "skip_invalid_model",
			ExecTime:   task.ExecTime,
			Model:      task.Model,
			Thinking:   task.Thinking,
			Verify:     task.Verify,
			Content:    task.Content,
			Started:    boolToInt(alreadyStarted),
			OccurredAt: cronLogTimestamp(),
		})
		return false
	}

	if !alreadyStarted {
		res, err := db.Exec(`UPDATE task_detail SET started = 1 WHERE id = ? AND started = 0`, task.ID)
		if err != nil {
			return false
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return false
		}
		logCronDetailStatusByID(db, task.ID, "update_started")
	}

	chatID := strings.TrimSpace(task.ChatID)
	if chatID == "" {
		chatID = fmt.Sprintf("%d@%d", task.MetaID, task.ID)
		_, _ = db.Exec(`UPDATE task_detail SET chat_id = ? WHERE id = ?`, chatID, task.ID)
		logCronDetailStatusByID(db, task.ID, "update_chat_id")
	}

	metadata, err := getAgentOutputForChat(p.AgentDir, p.currentDeviceID(), p.CacheTTL, chatID)
	if err != nil {
		if !alreadyStarted {
			_, _ = db.Exec(`UPDATE task_detail SET started = 0 WHERE id = ?`, task.ID)
			logCronDetailStatusByID(db, task.ID, "reset_started")
		}
		return false
	}
	metaBytes, _ := json.Marshal(metadata)
	var metaMap map[string]interface{}
	_ = json.Unmarshal(metaBytes, &metaMap)
	metaMap["agentId"] = task.AgentID
	metaMap["chat"] = chatID
	metaMap["type"] = chatTypeScheduledTask
	metaMap["cron_type"] = task.TaskType
	metaMap["thinking"] = task.Thinking
	if task.Thinking {
		metaMap["reasoning_effort"] = normalizeReasoningEffort(task.ReasoningEffort)
	} else {
		delete(metaMap, "reasoning_effort")
	}
	if task.Thinking && task.CapabilityEnabled {
		metaMap["capability_level"] = normalizeCapabilityLevel(task.CapabilityLevel)
	} else {
		delete(metaMap, "capability_level")
	}
	delete(metaMap, "capability_enabled")
	metaMap["verify"] = task.Verify
	metaMap["router_disable"] = task.RouterDisable
	injectProxyApplicationDataDirMetadata(metaMap, p.AgentDir)
	injectAgentAutoUpdateDisableMetadata(metaMap, metadata)
	mediaByAgentID := injectLiveAgentMediaIntoAgentList(metaMap)
	selectedAgent := selectedAgentMetadata(metadata, task.AgentID)
	attachLiveAgentMedia(selectedAgent, workspaceForAgent(metadata, task.AgentID), mediaByAgentID[strings.TrimSpace(task.AgentID)])
	metaMap["agent"] = selectedAgent
	if routerRemote := readAgentRouterRemote(p.AgentDir, p.currentDeviceID(), task.AgentID, p.CacheTTL); len(routerRemote) > 0 {
		metaMap["router_remote"] = routerRemote
	}
	if metaID := lastMetaRefID(task.MetaRef); metaID != "" {
		metaMap["META_ID"] = metaID
	}
	if schema := strings.TrimSpace(task.ResponseSchema); schema != "" {
		metaMap["response_schema"] = schema
	}
	modelCfg, err := lookupTokenConfigByModel(db, task.Model)
	if err != nil {
		if !alreadyStarted {
			_, _ = db.Exec(`UPDATE task_detail SET started = 0 WHERE id = ?`, task.ID)
			logCronDetailStatusByID(db, task.ID, "reset_started")
		}
		return false
	}
	injectConfiguredModelMetadata(metaMap, modelCfg)
	injectProxyProfileParityMetadata(metaMap)
	injectProxyDeviceIDMetadata(p, metaMap)

	reqData := map[string]interface{}{
		"model":    task.Model,
		"messages": []map[string]string{{"role": "user", "content": task.Content}},
		"stream":   true,
		"metadata": metaMap,
	}
	if strings.TrimSpace(task.ResponseSchema) != "" {
		reqData["response_format"] = map[string]interface{}{
			"type": "json_schema",
			"json_schema": map[string]interface{}{
				"name":   "scheduled_task_response",
				"schema": json.RawMessage(task.ResponseSchema),
			},
		}
	}
	syncForwardedChatRequestFlags(reqData, metaMap)
	body, _ := json.Marshal(reqData)

	appendChatLog(task.AgentID, chatID, chatTypeScheduledTask, "Q", "normal", string(body))
	token, err := lookupTokenByModel(db, task.Model)
	if err != nil {
		if !alreadyStarted {
			_, _ = db.Exec(`UPDATE task_detail SET started = 0 WHERE id = ?`, task.ID)
			logCronDetailStatusByID(db, task.ID, "reset_started")
		}
		return false
	}

	detailID := task.ID
	agentID := task.AgentID
	deviceID, _ := metaMap["deviceId"].(string)
	go func() {
		targetURL := strings.TrimRight(p.currentHost(), "/") + "/v1/chat/completions"
		req, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			if !alreadyStarted {
				_, _ = db.Exec(`UPDATE task_detail SET started = 0 WHERE id = ?`, detailID)
				logCronDetailStatusByID(db, detailID, "reset_started")
			}
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		setDeviceIDHeader(req, deviceID)
		if token != "" {
			req.Header.Set("Authorization", token)
		}

		resp, err := p.Client.Do(req)
		if err != nil {
			if !alreadyStarted {
				_, _ = db.Exec(`UPDATE task_detail SET started = 0 WHERE id = ?`, detailID)
				logCronDetailStatusByID(db, detailID, "reset_started")
			}
			return
		}
		defer resp.Body.Close()

		payload, readErr := io.ReadAll(resp.Body)
		if len(payload) > 0 {
			appendChatLog(agentID, chatID, chatTypeScheduledTask, "A", detectResponseType(string(payload)), string(payload))
		}
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if !alreadyStarted {
				_, _ = db.Exec(`UPDATE task_detail SET started = 0 WHERE id = ?`, detailID)
				logCronDetailStatusByID(db, detailID, "reset_started")
			}
			return
		}
		resultContent := extractSSEAssistantText(payload)
		_, _ = db.Exec(`UPDATE task_detail
			SET started = 3,
				result_content = ?,
				reply_state = CASE WHEN task_type != 'cron' AND ? != '' THEN 'pending' ELSE reply_state END,
				reply_uuid = CASE WHEN task_type != 'cron' AND ? != '' THEN '' ELSE reply_uuid END,
				reply_started_at = CASE WHEN task_type != 'cron' AND ? != '' THEN 0 ELSE reply_started_at END
			WHERE id = ?`, resultContent, resultContent, resultContent, resultContent, detailID)
		logCronDetailStatusByID(db, detailID, "complete")
	}()
	return true
}

func cronExecuteOnce(p *ProxyServer) {
	db, err := getDataDB()
	if err != nil {
		return
	}

	now := time.Now()
	oneHourAgo := now.Add(-1 * time.Hour)
	rows, err := db.Query(fmt.Sprintf(`SELECT id, meta_id, exec_time, agent_id, chat_id, meta_ref, task_type, model, thinking, reasoning_effort, capability_enabled, capability_level, %s, %s, content, response_schema FROM task_detail WHERE started = 0 AND exec_time <= ? AND exec_time >= ? ORDER BY exec_time, id`,
		"verify", "router_disable"),
		now.Unix(), oneHourAgo.Unix())
	if err != nil {
		return
	}
	defer rows.Close()

	var tasks []dueTask
	for rows.Next() {
		var item dueTask
		var thinking, verify, routerDisable int
		if err := rows.Scan(&item.ID, &item.MetaID, &item.ExecTime, &item.AgentID, &item.ChatID, &item.MetaRef, &item.TaskType, &item.Model, &thinking, &item.ReasoningEffort, &item.CapabilityEnabled, &item.CapabilityLevel, &verify, &routerDisable, &item.Content, &item.ResponseSchema); err != nil {
			continue
		}
		item.TaskType = sharedutil.NormalizeTaskType(item.TaskType)
		item.Thinking = thinking != 0
		item.ReasoningEffort = normalizeReasoningEffort(item.ReasoningEffort)
		item.Verify = verify != 0
		item.RouterDisable = routerDisable != 0
		tasks = append(tasks, item)
	}

	for _, task := range tasks {
		runDueTask(p, db, task, false)
	}
}

func startConnectPendingRequestSync(p *ProxyServer) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		syncConnectPendingRequests(p)
		for range ticker.C {
			syncConnectPendingRequests(p)
		}
	}()
	log.Println("[connect] pending request sync started (every 30 seconds)")
}

func startCronExecutor(p *ProxyServer) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		if err := syncSkillsWarnings(p); err != nil {
			log.Printf("[skills_warning] initial sync failed: %v", err)
		}
		cronExecuteOnce(p)
		for range ticker.C {
			if err := syncSkillsWarnings(p); err != nil {
				log.Printf("[skills_warning] periodic sync failed: %v", err)
			}
			cronExecuteOnce(p)
		}
	}()
	log.Println("[cron] task executor started (every 1 minute)")
}

// HandleCancel serves POST /api/cancel?chat=yyy
func (p *ProxyServer) HandleCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	chatID := r.URL.Query().Get("chat")
	if chatID == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": "chat is required"})
		return
	}
	key := connKey(chatID)
	connMu.Lock()
	ac, exists := connMap[key]
	if exists {
		// Send cancel marker then close channel
		if ac.ch != nil {
			ac.ch <- chatMsg{role: "X", content: ""}
			close(ac.ch)
			ac.ch = nil
		}
		ac.cancel()
		delete(connMap, key)
	}
	connMu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "cancelled": exists})
}

func (p *ProxyServer) processKnowledgeMetadata(metaMap map[string]interface{}, now time.Time, forceLastUpdate bool) error {
	if metaMap == nil {
		return nil
	}
	agentID, _ := metaMap["agentId"].(string)
	agentID = strings.TrimSpace(agentID)
	rawKnowledge, ok := metaMap["knowledge"]
	if !ok || rawKnowledge == nil {
		return nil
	}
	knowledge, ok := rawKnowledge.(map[string]interface{})
	if !ok {
		return nil
	}
	knowledgePath, pathErr := proxyKnowledgeDirForAgent(p.AgentDir, agentID)
	if pathErr != nil {
		return fmt.Errorf("resolve knowledge path: %w", pathErr)
	}
	knowledge["path"] = knowledgePath
	var (
		lastUpdate int64
		err        error
	)
	if agentID != "" {
		db, openErr := knowledgecore.OpenSharedDB(proxyAppDir())
		if openErr != nil {
			return fmt.Errorf("open knowledge runtime: %w", openErr)
		}
		lastUpdate, err = knowledgecore.GetLastUpdateForAgent(db, agentID)
		if err != nil {
			return fmt.Errorf("load knowledge last update: %w", err)
		}
		knowledge["lastUpdate"] = lastUpdate
		knowledgeCommit, err := knowledgecore.GetKnowledgeCommitForAgent(db, agentID)
		if err != nil {
			return fmt.Errorf("load knowledge commit: %w", err)
		}
		knowledge["knowledgeCommit"] = knowledgeCommit
	} else {
		lastUpdateRaw, exists := knowledge["lastUpdate"]
		if !exists {
			return nil
		}
		parsedLastUpdate, ok := sharedutil.ToInt64Value(lastUpdateRaw)
		if !ok || parsedLastUpdate < 0 {
			return nil
		}
		lastUpdate = parsedLastUpdate
	}
	if forceLastUpdate {
		return nil
	}

	interval := p.KnowledgeUpdateInterval
	if interval <= 0 {
		interval = 2 * time.Hour
	}
	lockWindow := p.KnowledgeUpdateLock
	if lockWindow <= 0 {
		lockWindow = 30 * time.Minute
	}

	nowMs := now.UnixMilli()
	if nowMs-lastUpdate <= interval.Milliseconds() {
		delete(knowledge, "lastUpdate")
		return nil
	}

	db, err := getDataDB()
	if err != nil {
		return err
	}
	if err := sharedutil.EnsureKnowledgeRequestLockRow(db, agentID); err != nil {
		return err
	}

	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin knowledge_update_lock tx: %w", err)
	}
	defer tx.Rollback()

	if err := sharedutil.EnsureKnowledgeRequestLockRowTx(tx, agentID); err != nil {
		return err
	}

	var lastRequestedAt int64
	if err := tx.QueryRow(`SELECT last_requested_at FROM knowledge_update_lock WHERE agent_id = ?`, agentID).Scan(&lastRequestedAt); err != nil {
		return fmt.Errorf("query knowledge_update_lock: %w", err)
	}
	if nowMs-lastRequestedAt <= lockWindow.Milliseconds() {
		delete(knowledge, "lastUpdate")
		return tx.Commit()
	}
	if _, err := tx.Exec(`UPDATE knowledge_update_lock SET last_requested_at = ? WHERE agent_id = ?`, nowMs, agentID); err != nil {
		return fmt.Errorf("update knowledge_update_lock: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit knowledge_update_lock: %w", err)
	}
	return nil
}

func updateKnowledgeManualTimestamps(now time.Time, agentID string) error {
	db, err := knowledgecore.OpenSharedDB(proxyAppDir())
	if err != nil {
		return fmt.Errorf("open knowledge runtime: %w", err)
	}
	agentID = strings.TrimSpace(agentID)
	if err := sharedutil.EnsureKnowledgeRequestLockRow(db, agentID); err != nil {
		return err
	}
	nowMs := now.UnixMilli()
	if err := knowledgecore.SetLastUpdateForAgent(db, agentID, nowMs); err != nil {
		return fmt.Errorf("set knowledge last update: %w", err)
	}
	if _, err := db.Exec(`UPDATE knowledge_update_lock SET last_requested_at = ? WHERE agent_id = ?`, nowMs, agentID); err != nil {
		return fmt.Errorf("update knowledge_update_lock: %w", err)
	}
	return nil
}

func persistKnowledgeCommitSelection(agentID string, value bool) error {
	db, err := knowledgecore.OpenSharedDB(proxyAppDir())
	if err != nil {
		return fmt.Errorf("open knowledge runtime: %w", err)
	}
	if err := knowledgecore.SetKnowledgeCommitForAgent(db, agentID, value); err != nil {
		return fmt.Errorf("set knowledge commit: %w", err)
	}
	return nil
}

func syncForwardedBoolField(reqData map[string]interface{}, metaMap map[string]interface{}, key string) {
	if reqData == nil || metaMap == nil {
		return
	}
	if value, ok := sharedutil.ToBoolValue(metaMap[key]); ok {
		metaMap[key] = value
		delete(reqData, key)
		return
	}
	if value, ok := sharedutil.ToBoolValue(reqData[key]); ok {
		metaMap[key] = value
	}
	delete(reqData, key)
}

// syncForwardedSiteField migrates the old `html` toggle to the `site`
// metadata key. Metadata values take precedence over legacy/current top-level
// aliases so all clients converge on one upstream field.
func syncForwardedSiteField(reqData map[string]interface{}, metaMap map[string]interface{}) {
	if reqData == nil || metaMap == nil {
		return
	}
	value, ok := sharedutil.ToBoolValue(metaMap["site"])
	if !ok {
		value, ok = sharedutil.ToBoolValue(metaMap["html"])
	}
	if !ok {
		value, ok = sharedutil.ToBoolValue(reqData["site"])
	}
	if !ok {
		value, ok = sharedutil.ToBoolValue(reqData["html"])
	}
	if ok {
		metaMap["site"] = value
	}
	delete(metaMap, "html")
	delete(reqData, "site")
	delete(reqData, "html")
}

func syncForwardedReasoningEffort(reqData map[string]interface{}, metaMap map[string]interface{}) {
	if reqData != nil {
		delete(reqData, "reasoning_effort")
	}
	if metaMap == nil {
		return
	}
	if thinking, ok := metaMap["thinking"].(bool); ok && !thinking {
		delete(metaMap, "reasoning_effort")
		return
	}
	value, ok := metaMap["reasoning_effort"].(string)
	if !ok {
		delete(metaMap, "reasoning_effort")
		return
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "low", "medium", "high":
		metaMap["reasoning_effort"] = strings.ToLower(strings.TrimSpace(value))
	default:
		delete(metaMap, "reasoning_effort")
	}
}

func syncForwardedCapabilityLevel(reqData map[string]interface{}, metaMap map[string]interface{}) {
	if reqData != nil {
		delete(reqData, "capability_level")
		delete(reqData, "capability_enabled")
	}
	if metaMap == nil {
		return
	}
	delete(metaMap, "capability_enabled")
	if thinking, ok := metaMap["thinking"].(bool); ok && !thinking {
		delete(metaMap, "capability_level")
		return
	}
	value, ok := metaMap["capability_level"].(string)
	if !ok {
		delete(metaMap, "capability_level")
		return
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "fast", "base", "deep":
		metaMap["capability_level"] = strings.ToLower(strings.TrimSpace(value))
	default:
		delete(metaMap, "capability_level")
	}
}

func syncForwardedChatRequestFlags(reqData map[string]interface{}, metaMap map[string]interface{}) {
	syncForwardedBoolField(reqData, metaMap, "thinking")
	syncForwardedReasoningEffort(reqData, metaMap)
	syncForwardedCapabilityLevel(reqData, metaMap)
	syncForwardedBoolField(reqData, metaMap, "verify")
	syncForwardedSiteField(reqData, metaMap)
	syncForwardedBoolField(reqData, metaMap, "router_disable")
}

func normalizeForwardedChatRequest(reqData map[string]interface{}) error {
	if reqData == nil {
		return fmt.Errorf("request body is required")
	}
	if rawMessages, ok := reqData["messages"].([]interface{}); ok && len(rawMessages) > 0 {
		delete(reqData, "message")
		return nil
	}
	if message, ok := reqData["message"]; ok && message != nil {
		reqData["messages"] = []map[string]interface{}{
			{"role": "user", "content": message},
		}
		delete(reqData, "message")
		return nil
	}
	return nil
}

// HandleChatCompletions proxies /v1/chat/completions with metadata injection.
func (p *ProxyServer) HandleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Read original request body
	bodyBytes, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusInternalServerError)
		return
	}

	// Parse as generic JSON map
	var reqData map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &reqData); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	// Inject metadata
	_, requestedChatID := requestChatContext(reqData["metadata"])
	metadata, err := getAgentOutputForChat(p.AgentDir, p.currentDeviceID(), p.CacheTTL, requestedChatID)
	if err != nil {
		log.Printf("agent scan error: %v", err)
		http.Error(w, "Failed to get agent metadata", http.StatusInternalServerError)
		return
	}

	// Convert AgentOutput to map for injection
	metaBytes, _ := json.Marshal(metadata)
	var metaMap map[string]interface{}
	json.Unmarshal(metaBytes, &metaMap)

	// Merge request metadata onto the shared Agent metadata and forward the
	// merged body as-is without any query-based metadata expansion.
	delete(metaMap, "capability_level")
	delete(metaMap, "capability_enabled")
	sharedutil.MergeMetadataFields(metaMap, reqData["metadata"])
	injectProxyApplicationDataDirMetadata(metaMap, p.AgentDir)
	injectAgentAutoUpdateDisableMetadata(metaMap, metadata)
	if db, err := getDataDB(); err != nil {
		log.Printf("provider config lookup failed: %v", err)
		http.Error(w, "Failed to read provider config", http.StatusInternalServerError)
		return
	} else if modelName, _ := reqData["model"].(string); strings.TrimSpace(modelName) != "" {
		modelCfg, err := lookupTokenConfigByModel(db, modelName)
		if err != nil {
			log.Printf("provider config lookup failed: %v", err)
			http.Error(w, "Failed to read provider config", http.StatusInternalServerError)
			return
		}
		injectConfiguredModelMetadata(metaMap, modelCfg)
	}
	knowledgeCommit := false
	knowledgeCommitProvided := false
	if mm, ok := reqData["metadata"].(map[string]interface{}); ok {
		if value, ok := sharedutil.ToBoolValue(mm["knowledge_commit"]); ok {
			knowledgeCommit = value
			knowledgeCommitProvided = true
		}
	}
	if knowledgeCommitProvided {
		agentID, _ := metaMap["agentId"].(string)
		if err := persistKnowledgeCommitSelection(strings.TrimSpace(agentID), knowledgeCommit); err != nil {
			log.Printf("knowledge commit persist error: %v", err)
			http.Error(w, "Failed to persist knowledge commit", http.StatusInternalServerError)
			return
		}
		if knowledgeMeta, ok := metaMap["knowledge"].(map[string]interface{}); ok {
			knowledgeMeta["knowledgeCommit"] = knowledgeCommit
		}
	}
	if err := p.processKnowledgeMetadata(metaMap, time.Now(), knowledgeCommit); err != nil {
		log.Printf("knowledge metadata process error: %v", err)
		http.Error(w, "Failed to process knowledge metadata", http.StatusInternalServerError)
		return
	}
	mediaByAgentID := injectLiveAgentMediaIntoAgentList(metaMap)
	reqData["metadata"] = metaMap
	syncForwardedChatRequestFlags(reqData, metaMap)

	// Extract agentId, chatId and type for chat logging
	var chatAgentID, chatID, chatType string
	if mm, ok := reqData["metadata"].(map[string]interface{}); ok {
		if v, ok := mm["agentId"].(string); ok {
			chatAgentID = v
		}
		if v, ok := mm["chat"].(string); ok {
			chatID = v
		}
		if v, ok := mm["type"].(string); ok {
			chatType = v
		}
	}
	chatType = normalizeChatType(chatType)
	if mm, ok := reqData["metadata"].(map[string]interface{}); ok {
		mm["type"] = chatType
		selectedAgent := selectedAgentMetadata(metadata, chatAgentID)
		attachLiveAgentMedia(selectedAgent, workspaceForAgent(metadata, chatAgentID), mediaByAgentID[strings.TrimSpace(chatAgentID)])
		mm["agent"] = selectedAgent
	}

	if err := normalizeForwardedChatRequest(reqData); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	injectProxySystemMetadata(metaMap)
	injectProxyProfileParityMetadata(metaMap)
	injectProxyDeviceIDMetadata(p, metaMap)
	reqData["metadata"] = metaMap

	// Cancel any existing connection for this chat, even if the bound agent changed.
	key := connKey(chatID)
	if chatID != "" {
		connMu.Lock()
		if old, exists := connMap[key]; exists {
			old.cancel()
			delete(connMap, key)
		}
		connMu.Unlock()
	}

	// Create cancellable context (not tied to client disconnect)
	ctx, cancel := context.WithCancel(context.Background())

	// Marshal modified body
	newBody, err := json.Marshal(reqData)
	if err != nil {
		cancel()
		http.Error(w, "Failed to marshal request", http.StatusInternalServerError)
		return
	}

	targetURL := strings.TrimRight(p.currentHost(), "/") + "/v1/chat/completions"
	proxyReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(newBody))
	if err != nil {
		cancel()
		http.Error(w, "Failed to create proxy request", http.StatusInternalServerError)
		return
	}

	// Start async writer goroutine and register active connection early so
	// /api/cancel can hit even before the first SSE chunk arrives.
	var ch chan chatMsg
	if chatID != "" {
		ch = make(chan chatMsg, 64)
		go func() {
			for msg := range ch {
				if msg.role == "X" {
					appendChatLog(chatAgentID, chatID, chatType, "X", msg.responseType, "")
					return
				}
				if msg.role == "A" && msg.content != "" {
					appendChatLog(chatAgentID, chatID, chatType, "A", msg.responseType, msg.content)
				}
			}
		}()

		connMu.Lock()
		connMap[key] = &activeConn{cancel: cancel, ch: ch, agentID: chatAgentID, chatID: chatID}
		connMu.Unlock()
	}

	// Copy original headers unchanged
	for k, vv := range r.Header {
		for _, v := range vv {
			proxyReq.Header.Add(k, v)
		}
	}
	proxyReq.Header.Set("Content-Length", fmt.Sprintf("%d", len(newBody)))
	proxyReq.Header.Set("Accept", "text/event-stream")
	deviceID, _ := metaMap["deviceId"].(string)
	setDeviceIDHeader(proxyReq, deviceID)

	resp, err := p.Client.Do(proxyReq)
	if err != nil {
		if chatID != "" {
			connMu.Lock()
			if ac, exists := connMap[key]; exists {
				delete(connMap, key)
				if ac.ch != nil {
					close(ac.ch)
					ac.ch = nil
				}
			}
			connMu.Unlock()
		}
		cancel()
		// /api/cancel may arrive while the upstream HTTP request is still
		// connecting. Its X marker is the user-facing result; do not add an
		// unrelated forwarding failure to the conversation history.
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
			return
		}
		if chatID != "" {
			appendChatLog(chatAgentID, chatID, chatType, "A", "abnormal", "Failed to forward request: "+err.Error())
		}
		http.Error(w, "Failed to forward request", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy response headers unchanged
	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	// Ensure SSE headers are set to prevent Go's ResponseWriter from
	// buffering the first 512 bytes for Content-Type sniffing.
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/event-stream")
	}
	// Disable any proxy/CDN buffering
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	// Save the normalized forwarded request body so request logs match the
	// metadata that actually reached the upstream proxy boundary.
	if chatID != "" {
		go appendChatLog(chatAgentID, chatID, chatType, "Q", "normal", string(newBody))
	}

	w.WriteHeader(resp.StatusCode)

	// Stream response: read and flush each chunk, async write to SQLite
	sawAbnormalPacket := false
	sawDoneMarker := false
	flusher, ok := w.(http.Flusher)
	if !ok {
		payload, copyErr := io.ReadAll(resp.Body)
		if len(payload) > 0 {
			_, _ = w.Write(payload)
			if ch != nil {
				payloadBuf := append([]byte(nil), payload...)
				for _, event := range splitCompleteSSEEvents(&payloadBuf) {
					if sseEventHasDoneMarker(event) {
						sawDoneMarker = true
					}
					responseType := detectResponseType(event)
					if responseType == "abnormal" {
						sawAbnormalPacket = true
					}
					ch <- chatMsg{role: "A", content: event, responseType: responseType}
				}
				for _, event := range flushTrailingSSEBytes(&payloadBuf) {
					if sseEventHasDoneMarker(event) {
						sawDoneMarker = true
					}
					responseType := detectResponseType(event)
					if responseType == "abnormal" {
						sawAbnormalPacket = true
					}
					ch <- chatMsg{role: "A", content: event, responseType: responseType}
				}
			}
		}
		if copyErr != nil && !errors.Is(copyErr, io.EOF) && !errors.Is(ctx.Err(), context.Canceled) && !sawDoneMarker && !sawAbnormalPacket {
			sawAbnormalPacket = queueSSEStreamInterruptedLog(ch, copyErr) || sawAbnormalPacket
		} else if !errors.Is(ctx.Err(), context.Canceled) && !sawDoneMarker && !sawAbnormalPacket {
			sawAbnormalPacket = queueSSEStreamInterruptedLog(ch, io.EOF) || sawAbnormalPacket
		}
		if ch != nil {
			close(ch)
		}
		if knowledgeCommit {
			if err := updateKnowledgeManualTimestamps(time.Now(), chatAgentID); err != nil {
				log.Printf("knowledge manual update failed: %v", err)
			}
		}
		if chatID != "" {
			connMu.Lock()
			delete(connMap, key)
			connMu.Unlock()
		}
		cancel()
		return
	}

	buf := make([]byte, 256)
	logBuf := make([]byte, 0, 1024)
	var streamErr error
	clientDisconnected := false
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if !clientDisconnected {
				if _, writeErr := w.Write(buf[:n]); writeErr != nil {
					// Continue persisting the upstream stream after a browser reload;
					// /api/restore will serve those events to the replacement page.
					clientDisconnected = true
				} else {
					flusher.Flush()
				}
			}
			if ch != nil {
				logBuf = append(logBuf, buf[:n]...)
				for _, event := range splitCompleteSSEEvents(&logBuf) {
					if sseEventHasDoneMarker(event) {
						sawDoneMarker = true
					}
					responseType := detectResponseType(event)
					if responseType == "abnormal" {
						sawAbnormalPacket = true
					}
					ch <- chatMsg{role: "A", content: event, responseType: responseType}
				}
			}
		}
		if err != nil {
			streamErr = err
			break
		}
	}
	if ch != nil {
		for _, event := range flushTrailingSSEBytes(&logBuf) {
			if sseEventHasDoneMarker(event) {
				sawDoneMarker = true
			}
			responseType := detectResponseType(event)
			if responseType == "abnormal" {
				sawAbnormalPacket = true
			}
			ch <- chatMsg{role: "A", content: event, responseType: responseType}
		}
		if streamErr != nil && !errors.Is(ctx.Err(), context.Canceled) && !sawDoneMarker && !sawAbnormalPacket {
			sawAbnormalPacket = queueSSEStreamInterruptedLog(ch, streamErr) || sawAbnormalPacket
		}
		close(ch)
	}
	if knowledgeCommit {
		if err := updateKnowledgeManualTimestamps(time.Now(), chatAgentID); err != nil {
			log.Printf("knowledge manual update failed: %v", err)
		}
	}

	// Clean up connection
	if chatID != "" {
		connMu.Lock()
		delete(connMap, key)
		connMu.Unlock()
	}
	cancel()
}

// HandleInstallApp serves GET /install_app. The default response remains the
// legacy app-name array; details=1 additionally returns the UI scan settings
// sourced from config/config.json.
func (p *ProxyServer) HandleInstallApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	config := configuredProxyInstallAppConfig()
	if r.URL.Query().Get("details") == "1" {
		// A details request is the browser's scheduled scan. Do not let the
		// server-side availability cache extend its configured scan interval.
		proxyResetInstallAppAvailabilityCache()
	}
	apps := proxyFilterMissingInstallApps(mergeInstallApps(detectRequiredInstallApps(), strings.Join(config.Apps, ",")))
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Query().Get("details") == "1" {
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"apps":     apps,
			"interval": config.Interval,
			"content":  config.Content,
		})
		return
	}
	w.Header().Set("Cache-Control", "max-age=300")
	json.NewEncoder(w).Encode(apps)
}

// ═══════════════════════════════════════════════════════════════════════════
// CLI entry point
// ═══════════════════════════════════════════════════════════════════════════

type serveOptions struct {
	port                      int
	host                      string
	agentDir                  string
	defaultDir                string
	device                    string
	agentCacheMs              int
	connectCacheMs            int
	siteDir                   string
	connectTimeoutMs          int
	knowledgeUpdateIntervalMs int
	knowledgeUpdateLockMs     int
	reply                     string
	pluginExecTimeoutMs       int
}

const defaultConnectAutoReply = connectsvc.DefaultAutoReply

func resolveServeReply(reply string) string {
	return connectsvc.ResolveAutoReply(reply)
}

func validateProxyServicePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("--port must be between 1 and 65535")
	}
	return nil
}

func validateServeOptions(opts serveOptions) error {
	if err := validateProxyServicePort(opts.port); err != nil {
		return err
	}
	_, err := validateProxyHost(opts.host)
	return err
}

func flagProvided(fs *flag.FlagSet, name string) bool {
	provided := false
	fs.Visit(func(f *flag.Flag) {
		if f != nil && f.Name == name {
			provided = true
		}
	})
	return provided
}

func configuredProxyServicePort() int {
	value := strings.TrimSpace(configuredProxyStringValue("port"))
	port, err := strconv.Atoi(value)
	if err != nil || validateProxyServicePort(port) != nil {
		return proxyServicePort
	}
	return port
}

var proxyStartupConfigWriteMu sync.Mutex

func updateProxyStartupConfig(data map[string]interface{}) error {
	if len(data) == 0 {
		return nil
	}
	proxyStartupConfigWriteMu.Lock()
	defer proxyStartupConfigWriteMu.Unlock()

	raw, path, err := readProxyStartupConfigRaw()
	if err != nil {
		return err
	}
	if raw == nil {
		raw = map[string]interface{}{}
	}
	for key, value := range data {
		key = strings.TrimSpace(key)
		if key != "" {
			raw[key] = value
		}
	}
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("cannot resolve config/config.json path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".config.json-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(append(out, '\n')); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func writeProxyStartupConfig(data map[string]interface{}) {
	if err := updateProxyStartupConfig(data); err != nil {
		log.Printf("config/config.json: write failed: %v", err)
	}
}

func proxyAppDir() string {
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return runtimepaths.MacAppRuntimeBaseDir(home, runtimepaths.DeepRightMacBundleIdentifier, runtimepaths.DeepRightAppName)
		}
	}
	if runtime.GOOS == "linux" && proxyInstallAppIsWSL() {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return filepath.Join(home, runtimepaths.DeepRightAppName)
		}
	}
	if runtimeDir := strings.TrimSpace(os.Getenv("DEEPRIGHT_INTEGRATION_RUNTIME_DIR")); runtimeDir != "" {
		if abs, err := filepath.Abs(runtimeDir); err == nil {
			return abs
		}
		return filepath.Clean(runtimeDir)
	}
	if resourcesDir := configuredProxyStringValue("resources-dir"); resourcesDir != "" {
		if abs, err := filepath.Abs(resourcesDir); err == nil {
			return abs
		}
		return filepath.Clean(resourcesDir)
	}
	if appDir := configuredProxyStringValue("app-dir"); appDir != "" {
		if abs, err := filepath.Abs(appDir); err == nil {
			return abs
		}
		return filepath.Clean(appDir)
	}
	if appPath := configuredProxyStringValue("app"); appPath != "" {
		dir := filepath.Dir(appPath)
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
		return filepath.Clean(dir)
	}
	if cwd, err := os.Getwd(); err == nil {
		if abs, err := filepath.Abs(cwd); err == nil {
			return abs
		}
		return filepath.Clean(cwd)
	}
	return "."
}

func resolveServeDefaultDir(defaultDir string) (string, error) {
	defaultDir = strings.TrimSpace(defaultDir)
	if defaultDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("get current directory for default default-dir: %w", err)
		}
		defaultDir = filepath.Join(cwd, "config")
	}
	absPath, err := filepath.Abs(defaultDir)
	if err != nil {
		return "", fmt.Errorf("cannot resolve default-dir: %w", err)
	}
	return absPath, nil
}

func ensureServeDefaultAgentScaffold(agentDir, defaultDir string) error {
	entries, err := os.ReadDir(agentDir)
	if err != nil {
		return fmt.Errorf("read agent-dir: %w", err)
	}
	if len(entries) != 0 {
		return nil
	}
	resolvedDefaultDir, err := resolveServeDefaultDir(defaultDir)
	if err != nil {
		return err
	}
	info, err := os.Stat(resolvedDefaultDir)
	if err != nil {
		return fmt.Errorf("default-dir unavailable: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("default-dir is not a directory: %s", resolvedDefaultDir)
	}
	defAgentDir := filepath.Join(agentDir, "DEF_AGENT")
	if err := copyDir(resolvedDefaultDir, defAgentDir); err != nil {
		_ = os.RemoveAll(defAgentDir)
		return fmt.Errorf("failed to copy default-dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(defAgentDir, "skills"), 0o755); err != nil {
		return fmt.Errorf("create default agent scaffold: %w", err)
	}
	return nil
}

func readConfigVersionFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var raw struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return ""
	}
	return strings.TrimSpace(raw.Version)
}

func syncDefaultAgentVersion(agentDir, defaultDir string) error {
	resolvedDefaultDir, err := resolveServeDefaultDir(defaultDir)
	if err != nil {
		return err
	}
	version := readConfigVersionFile(filepath.Join(resolvedDefaultDir, "config.json"))
	if version == "" {
		return nil
	}
	defAgentDir := filepath.Join(strings.TrimSpace(agentDir), "DEF_AGENT")
	info, err := os.Stat(defAgentDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	configPath := filepath.Join(defAgentDir, "config.json")
	cfg := map[string]interface{}{}
	data, err := os.ReadFile(configPath)
	if err == nil {
		if len(bytes.TrimSpace(data)) != 0 {
			if err := json.Unmarshal(data, &cfg); err != nil {
				return fmt.Errorf("parse default agent config: %w", err)
			}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read default agent config: %w", err)
	}
	if current, _ := cfg["version"].(string); strings.TrimSpace(current) == version {
		return nil
	}
	cfg["version"] = version
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal default agent config: %w", err)
	}
	if err := os.WriteFile(configPath, append(out, '\n'), 0o644); err != nil {
		return fmt.Errorf("write default agent config: %w", err)
	}
	return nil
}

func newServeFlagSet(name string, opts *serveOptions) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	opts.port = configuredProxyServicePort()
	fs.IntVar(&opts.port, "port", opts.port, "proxy listen port")
	fs.StringVar(&opts.host, "host", configuredProxyHost(), "upstream server URL")
	fs.StringVar(&opts.agentDir, "agent-dir", "", "agent directory (required)")
	fs.StringVar(&opts.defaultDir, "default-dir", "", "default agent template directory (default: ./config under startup dir)")
	fs.StringVar(&opts.device, "device", "", "device ID (auto-generated if empty)")
	fs.IntVar(&opts.agentCacheMs, "agent-cache", 10000, "agent metadata cache TTL in ms")
	fs.IntVar(&opts.connectCacheMs, "connect-cache", 10000, "connect metadata cache TTL in ms")
	fs.StringVar(&opts.siteDir, "site", "", "static site directory (default: ./site)")
	fs.IntVar(&opts.connectTimeoutMs, "connect_timeout", 15000, "upstream connect timeout in ms")
	fs.IntVar(&opts.knowledgeUpdateIntervalMs, "knowledge_update_interval", 7200000, "knowledge lastUpdate refresh interval in ms")
	fs.IntVar(&opts.knowledgeUpdateLockMs, "knowledge_update_lock", 1800000, "knowledge refresh request lock window in ms")
	fs.StringVar(&opts.reply, "reply", "", "reply text sent once per plugin when scheduled details are created")
	fs.IntVar(&opts.pluginExecTimeoutMs, "plugin_exec_timeout", defaultPluginExecTimeoutMs, "plugin exec timeout in ms")
	return fs
}

func runServe(opts serveOptions) {
	opts.reply = resolveServeReply(opts.reply)
	if err := validateServeOptions(opts); err != nil {
		log.Fatal(err)
	}
	metadataCacheSettings, err := configuredProxyMetadataCacheSettings()
	if err != nil {
		log.Fatal(err)
	}
	if strings.TrimSpace(opts.agentDir) == "" {
		fmt.Fprintln(os.Stderr, "error: --agent-dir is required")
		os.Exit(1)
	}
	startupDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("cannot get cwd: %v", err)
	}
	startupDir, err = filepath.Abs(startupDir)
	if err != nil {
		log.Fatalf("cannot resolve startup dir: %v", err)
	}
	defaultDir, err := resolveServeDefaultDir(opts.defaultDir)
	if err != nil {
		log.Fatalf("cannot resolve default-dir: %v", err)
	}
	opts.defaultDir = defaultDir
	if err := ensureServeDefaultAgentScaffold(opts.agentDir, opts.defaultDir); err != nil {
		log.Fatalf("cannot prepare agent-dir: %v", err)
	}
	if err := syncDefaultAgentVersion(opts.agentDir, opts.defaultDir); err != nil {
		log.Printf("sync default agent version skipped: %v", err)
	}

	writeProxyStartupConfig(map[string]interface{}{
		"app":                       firstNonEmpty(resolveExecutablePath(os.Args[0]), os.Args[0]),
		"app-dir":                   startupDir,
		"port":                      opts.port,
		"host":                      opts.host,
		"agent-dir":                 opts.agentDir,
		"default-dir":               opts.defaultDir,
		"device":                    opts.device,
		"agent-cache":               opts.agentCacheMs,
		"connect-cache":             opts.connectCacheMs,
		"site":                      opts.siteDir,
		"connect_timeout":           opts.connectTimeoutMs,
		"knowledge_update_interval": opts.knowledgeUpdateIntervalMs,
		"knowledge_update_lock":     opts.knowledgeUpdateLockMs,
		"reply":                     opts.reply,
		"plugin_exec_timeout":       opts.pluginExecTimeoutMs,
	})
	warmProxySystemEnvironment()

	site := strings.TrimSpace(opts.siteDir)
	if site == "" {
		cwd, err := os.Getwd()
		if err != nil {
			log.Fatalf("cannot get cwd: %v", err)
		}
		site = filepath.Join(cwd, "site")
	} else {
		var err error
		site, err = filepath.Abs(site)
		if err != nil {
			log.Fatalf("cannot resolve site path: %v", err)
		}
	}

	connectTimeout := time.Duration(opts.connectTimeoutMs) * time.Millisecond
	client := sharedutil.NewProxyClient(connectTimeout)
	connectSvc, err := connectsvc.NewService(connectsvc.Options{
		DBPath:   "data",
		AgentDir: opts.agentDir,
		CacheTTL: time.Duration(opts.connectCacheMs) * time.Millisecond,
	})
	if err != nil {
		log.Fatalf("cannot init connect service: %v", err)
	}
	defer connectSvc.Close()

	proxy := &ProxyServer{
		Host:                     opts.host,
		AgentDir:                 opts.agentDir,
		DefaultDir:               opts.defaultDir,
		DeviceID:                 resolveProxyDeviceID(opts.device),
		refreshDeviceIDFromStore: true,
		CacheTTL:                 time.Duration(opts.agentCacheMs) * time.Millisecond,
		SiteDir:                  site,
		ConnectTimeout:           connectTimeout,
		KnowledgeUpdateInterval:  time.Duration(opts.knowledgeUpdateIntervalMs) * time.Millisecond,
		KnowledgeUpdateLock:      time.Duration(opts.knowledgeUpdateLockMs) * time.Millisecond,
		Client:                   client,
		ConnectCacheTTL:          time.Duration(opts.connectCacheMs) * time.Millisecond,
		AutoReply:                strings.TrimSpace(opts.reply),
		ConnectService:           connectSvc,
		PluginExecTimeout:        time.Duration(opts.pluginExecTimeoutMs) * time.Millisecond,
		PluginRefreshInterval:    metadataCacheSettings.PluginInterval,
		PluginCacheTTL:           metadataCacheSettings.PluginCache,
		SkillsRefreshInterval:    metadataCacheSettings.SkillsInterval,
		SkillsCacheTTL:           metadataCacheSettings.SkillsCache,
		PluginMetaCache:          connectsvc.NewPluginMetaCache(metadataCacheSettings.PluginInterval, metadataCacheSettings.PluginCache),
	}
	proxy.startMetadataRefresh()
	startCronExecutor(proxy)
	startConnectPendingRequestSync(proxy)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/connect/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": 0})
	})
	connectHandler := connectsvc.NewDynamicHTTPHandler(func(_ *http.Request) (*connectsvc.Service, func(), error) {
		return proxy.borrowConnectService()
	})
	mux.Handle("/api/connect/meta", connectHandler)
	mux.Handle("/api/connect/request", connectHandler)
	mux.Handle("/api/connect/response", connectHandler)
	mux.HandleFunc("/v1/chat/completions", proxy.HandleChatCompletions)
	mux.HandleFunc("/api/host", proxy.HandleHost)
	mux.HandleFunc("/api/profile_parity", proxy.HandleProfileParitySettings)
	mux.HandleFunc("/install_app", proxy.HandleInstallApp)
	mux.HandleFunc("/api/agentId", proxy.HandleAgentIDs)
	mux.HandleFunc("/api/swarm_agent", proxy.HandleSwarmAgents)
	mux.HandleFunc("/api/deviceId", proxy.HandleDeviceID)
	mux.HandleFunc("/api/system_environment", handleProxySystemEnvironmentSettings())
	mux.HandleFunc("/api/plugins/meta", proxy.HandlePluginsMeta)
	mux.HandleFunc("/api/plugins/status", proxy.HandlePluginsStatus)
	mux.HandleFunc("/api/plugins/config", proxy.HandlePluginsConfig)
	mux.HandleFunc("/api/plugins/start", proxy.HandlePluginsStart)
	mux.HandleFunc("/api/plugins/stop", proxy.HandlePluginsStop)
	mux.HandleFunc("/api/plugins/exec", proxy.HandlePluginsExec)
	mux.HandleFunc("/api/plugins/log", proxy.HandlePluginsLog)
	mux.HandleFunc("/api/folder", proxy.HandleFolder)
	mux.HandleFunc("/api/skills", proxy.HandleSkills)
	mux.HandleFunc("/api/skill_state", proxy.HandleSkillState)
	mux.HandleFunc("/skills_warning", proxy.HandleSkillsWarning)
	mux.HandleFunc("/api/files", proxy.HandleFiles)
	mux.HandleFunc("/api/data", proxy.HandleData)
	mux.HandleFunc("/api/workspace", proxy.HandleWorkspace)
	mux.HandleFunc("/api/url_preview_probe", proxy.HandleURLPreviewProbe)
	mux.HandleFunc("/file/lastUpdate", proxy.HandleFileLastUpdate)
	mux.HandleFunc("/api/edit", proxy.HandleEdit)
	mux.HandleFunc("/api/del", proxy.HandleDel)
	mux.HandleFunc("/api/raw", proxy.HandleRaw)
	mux.HandleFunc("/api/heartbeat", proxy.HandleHeartbeat)
	mux.HandleFunc("/api/log_cleanup_status", handleProxyLogCleanupStatus)
	mux.HandleFunc("/api/agent/init", proxy.HandleAgentInit)
	mux.HandleFunc("/api/agent/auto-update-disable", proxy.HandleAgentAutoUpdateDisable)
	mux.HandleFunc("/api/agent/delete", proxy.HandleAgentDelete)
	mux.HandleFunc("/api/agent/create", proxy.HandleAgentCreate)
	mux.HandleFunc("/api/upload", proxy.HandleUpload)
	mux.HandleFunc("/api/config", proxy.HandleSwarm)
	mux.HandleFunc("/api/token", proxy.HandleToken)
	mux.HandleFunc("/api/asr", proxy.HandleASR)
	mux.HandleFunc("/api/consume", proxy.HandleConsume)
	mux.HandleFunc("/api/sandbox", proxy.HandleSandbox)
	mux.HandleFunc("/api/sandbox=off", proxy.HandleSandbox)
	mux.HandleFunc("/api/sandbox=filepick", proxy.HandleSandbox)
	mux.HandleFunc("/api/sandbox=net", proxy.HandleSandbox)
	mux.HandleFunc("/api/sandbox=filepick_net", proxy.HandleSandbox)
	mux.HandleFunc("/api/sandbox_status", proxy.HandleSandboxStatus)
	mux.HandleFunc("/api/cron/create", proxy.HandleCron)
	mux.HandleFunc("/api/cron/detail/metadata", proxy.HandleCronMetadata)
	mux.HandleFunc("/api/cron/delete", proxy.HandleCronDelete)
	mux.HandleFunc("/api/cron/detail/delete", proxy.HandleCronDetailDelete)
	mux.HandleFunc("/api/cron/detail/list", proxy.HandleCronDetailList)
	mux.HandleFunc("/api/cron/detail/status", proxy.HandleCronDetailStatus)
	mux.HandleFunc("/api/cancel", proxy.HandleCancel)
	mux.HandleFunc("/api/restore", proxy.HandleRestore)
	mux.HandleFunc("/api/session_recovery_candidates", proxy.HandleSessionRecoveryCandidates)
	mux.HandleFunc("/api/chat_session_log", proxy.HandleChatSessionLog)
	mux.HandleFunc("/log_skill", proxy.HandleLogSkill)
	mux.HandleFunc("/log_skill_status", proxy.HandleLogSkillStatus)
	mux.HandleFunc("/api/download", proxy.HandleDownload)
	mux.HandleFunc("/api/cmd", proxy.HandleCmd)
	mux.HandleFunc("/api/kill", proxy.HandleKill)
	mux.HandleFunc("/knowledge", proxy.HandleKnowledge)
	mux.HandleFunc("/knowledge/", proxy.HandleKnowledge)
	mux.HandleFunc("/knowledge_lastUpdate", proxy.HandleKnowledgeLastUpdate)
	mux.HandleFunc("/knowledge_path", proxy.HandleKnowledgePath)

	if err := server.Register(mux, site); err != nil {
		log.Printf("static: %v (skipping)", err)
	}

	addr := fmt.Sprintf(":%d", opts.port)
	log.Printf("proxy started on %s → %s", addr, opts.host)
	log.Printf("site: %s", proxyBrowserURL(opts.port))
	log.Printf("agent-dir: %s, device: %s", opts.agentDir, opts.device)
	startProxyLogRetentionCleanup(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		browserURL := proxyBrowserURL(opts.port)
		if err := sharedutil.OpenBrowserMaximized(browserURL); err != nil {
			log.Printf("open browser failed: %v", err)
			return
		}
		log.Printf("browser opened maximized: %s", browserURL)
	}()

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func parseBoolValue(flagName, value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "1", "true", "yes", "y", "on":
		return true, nil
	case "0", "false", "no", "n", "off":
		return false, nil
	default:
		return false, fmt.Errorf("invalid %s value: %s", flagName, value)
	}
}

func parseArgs(args []string, cycle *int, rawTime, agentID, chatID, model, content *string, thinking, routerDisable *bool, cronExpr, agentDir *string) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			continue
		}
		key := strings.TrimPrefix(arg, "--")
		value := ""
		hasValue := false
		if parts := strings.SplitN(key, "=", 2); len(parts) == 2 {
			key = parts[0]
			value = parts[1]
			hasValue = true
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			value = args[i+1]
			hasValue = true
			i++
		}

		switch key {
		case "cycle":
			if cycle == nil {
				continue
			}
			if !hasValue {
				return fmt.Errorf("cycle requires a value")
			}
			if _, err := fmt.Sscanf(value, "%d", cycle); err != nil {
				return fmt.Errorf("invalid cycle: %s", value)
			}
		case "time", "rawTime":
			if rawTime != nil && hasValue {
				*rawTime = value
			}
		case "agent", "agentId":
			if agentID != nil && hasValue {
				*agentID = value
			}
		case "agent-dir":
			if agentDir != nil && hasValue {
				*agentDir = value
			}
		case "chat", "chatId":
			if chatID != nil && hasValue {
				*chatID = value
			}
		case "model":
			if model != nil && hasValue {
				*model = value
			}
		case "content":
			if content != nil && hasValue {
				*content = value
			}
		case "cron":
			if cronExpr != nil && hasValue {
				*cronExpr = value
			}
		case "thinking":
			if thinking == nil {
				continue
			}
			if !hasValue {
				*thinking = true
				continue
			}
			parsed, err := parseBoolValue("thinking", value)
			if err != nil {
				return err
			}
			*thinking = parsed
		case "router_disable":
			if routerDisable == nil {
				continue
			}
			if !hasValue {
				*routerDisable = true
				continue
			}
			parsed, err := parseBoolValue("router_disable", value)
			if err != nil {
				return err
			}
			*routerDisable = parsed
		}
	}
	return nil
}

func resolveAgentDir(agentDir string) (string, error) {
	agentDir = strings.TrimSpace(agentDir)
	if agentDir == "" {
		agentDir = configuredProxyStringValue("agent-dir")
	}
	if agentDir == "" {
		agentDir = strings.TrimSpace(os.Getenv("AGENT_DIR"))
	}
	if agentDir == "" {
		if info, err := os.Stat("agents"); err == nil && info.IsDir() {
			agentDir = "agents"
		}
	}
	if agentDir == "" {
		return "", fmt.Errorf("agent-dir is required for agent validation")
	}
	absPath, err := filepath.Abs(agentDir)
	if err != nil {
		return "", fmt.Errorf("cannot resolve agent-dir: %w", err)
	}
	return absPath, nil
}

func resolveProxyDeviceID(deviceID string) string {
	if savedDevice, found := readProxyPersistentDeviceID(); found {
		return savedDevice
	}
	deviceID = strings.TrimSpace(deviceID)
	if deviceID != "" {
		return deviceID
	}
	return configuredProxyStringValue("device")
}

func validateAgentExists(agentDir, agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return fmt.Errorf("agent is required")
	}
	cleanDir := filepath.Clean(agentDir)
	if filepath.Base(cleanDir) == agentID {
		if info, err := os.Stat(cleanDir); err == nil && info.IsDir() {
			return nil
		}
	}
	info, err := os.Stat(filepath.Join(agentDir, agentID))
	if err != nil || !info.IsDir() {
		return fmt.Errorf("agent not found: %s", agentID)
	}
	return nil
}

func validateProxyAgentExists(agentDir, deviceID, agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return fmt.Errorf("agentId is required")
	}
	cleanDir := filepath.Clean(agentDir)
	if filepath.Base(cleanDir) == agentID {
		if info, err := os.Stat(cleanDir); err == nil && info.IsDir() {
			return nil
		}
	}
	metadata, err := getAgentOutput(agentDir, deviceID, 10*time.Second)
	if err != nil {
		return fmt.Errorf("agent scan error: %w", err)
	}
	for _, agent := range metadata.Agents {
		if agent.AgentID == agentID {
			return nil
		}
	}
	return fmt.Errorf("agent not found: %s", agentID)
}

func validateCreateArgs(cycle int, rawTime, agentID, model, content string) error {
	if cycle < 0 || cycle > 5 {
		return fmt.Errorf("cycle must be one of 0,1,2,3,4,5")
	}
	if strings.TrimSpace(rawTime) == "" {
		return fmt.Errorf("time is required, format: yyyy-MM-dd hh:mm")
	}
	if _, err := time.ParseInLocation("2006-01-02 15:04", rawTime, time.Local); err != nil {
		return fmt.Errorf("invalid time format: %w", err)
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("agent is required")
	}
	if strings.TrimSpace(model) == "" {
		return fmt.Errorf("model is required")
	}
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("content is required")
	}
	return nil
}

func validateCreateCronArgs(cronExpr, agentID, model, content string) error {
	if strings.TrimSpace(cronExpr) == "" {
		return fmt.Errorf("cron is required")
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("agent is required")
	}
	if strings.TrimSpace(model) == "" {
		return fmt.Errorf("model is required")
	}
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("content is required")
	}
	return nil
}

func printCronFindMetaHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy cron find-meta [options]")
	fmt.Println("  proxy find-meta [options]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --agent=ID / --agentId ID      按 AgentId 精确匹配")
	fmt.Println("  --chat=ID / --chatId ID        按 ChatId 精确匹配")
	fmt.Println("  --model=NAME                   按模型精确匹配")
	fmt.Println("  --content=TEXT                 按内容模糊匹配")
	fmt.Println("  --cycle=INT                    按执行周期精确匹配")
	fmt.Println("  --time='YYYY-MM-DD HH:MM'      查询指定开始执行时间点")
	fmt.Println("  --date='YYYY-MM-DD'            查询指定开始执行日期")
	fmt.Println("  --from='YYYY-MM-DD HH:MM'      开始执行时间范围起点")
	fmt.Println("  --to='YYYY-MM-DD HH:MM'        开始执行时间范围终点")
	fmt.Println("")
	fmt.Println("Notes:")
	fmt.Println("  未指定的维度表示全部匹配。")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy cron find-meta --content '每15分钟检查一次上游接口健康' --model OpenAI --chatId chat-001")
	fmt.Println("  proxy find-meta --agent A --cycle 4 --from '2026-05-03 00:00' --to '2026-05-04 00:00'")
}

func printCronFindDetailHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy cron find-detail [options]")
	fmt.Println("  proxy find-detail [options]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --meta=ID / --metaId ID        按元数据 ID 精确匹配，支持 1 或 cron_1")
	fmt.Println("  --agent=ID / --agentId ID      按 AgentId 精确匹配")
	fmt.Println("  --chat=ID / --chatId ID        按 ChatId 精确匹配")
	fmt.Println("  --model=NAME                   按模型精确匹配")
	fmt.Println("  --content=TEXT                 按内容模糊匹配")
	fmt.Println("  --cycle=INT                    按执行周期精确匹配")
	fmt.Println("  --time='YYYY-MM-DD HH:MM'      查询指定执行时间点")
	fmt.Println("  --date='YYYY-MM-DD'            查询指定执行日期")
	fmt.Println("  --from='YYYY-MM-DD HH:MM'      执行时间范围起点")
	fmt.Println("  --to='YYYY-MM-DD HH:MM'        执行时间范围终点")
	fmt.Println("")
	fmt.Println("Notes:")
	fmt.Println("  未指定的维度表示全部匹配。")
	fmt.Println("  未指定时间条件时，默认只查询当前时间之后的任务明细。")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy cron find-detail --metaId cron_1 --content '每15分钟检查一次上游接口健康' --model OpenAI --cycle 4 --chatId chat-001")
	fmt.Println("  proxy find-detail --agent A --date 2026-05-03")
}

func printCronDeleteMetaHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy cron delete-meta [options]")
	fmt.Println("  proxy delete-meta [options]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --id=ID                        按元数据 ID 删除，支持 1 / cron_1 / meta_1")
	fmt.Println("  --agent=ID / --agentId ID      按 AgentId 精确匹配")
	fmt.Println("  --chat=ID / --chatId ID        按 ChatId 精确匹配")
	fmt.Println("  --model=NAME                   按模型精确匹配")
	fmt.Println("  --content=TEXT                 按内容模糊匹配")
	fmt.Println("  --cycle=INT                    按执行周期精确匹配")
	fmt.Println("  --time='YYYY-MM-DD HH:MM'      删除指定开始执行时间点的元数据")
	fmt.Println("  --date='YYYY-MM-DD'            删除指定开始执行日期的元数据")
	fmt.Println("  --from='YYYY-MM-DD HH:MM'      开始执行时间范围起点")
	fmt.Println("  --to='YYYY-MM-DD HH:MM'        开始执行时间范围终点")
	fmt.Println("")
	fmt.Println("Notes:")
	fmt.Println("  delete-meta 会同时删除匹配元数据下的全部任务明细。")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy cron delete-meta --id meta_1")
	fmt.Println("  proxy delete-meta --agent A --cycle 4 --date 2026-05-03")
}

func printCronDeleteDetailHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy cron delete-detail [options]")
	fmt.Println("  proxy delete-detail [options]")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  --detailId=ID                  按明细 ID 删除，支持 1 / detail_1")
	fmt.Println("  --meta=ID / --metaId ID        删除指定元数据下全部匹配明细，支持 1 / cron_1 / meta_1")
	fmt.Println("  --agent=ID / --agentId ID      按 AgentId 精确匹配")
	fmt.Println("  --chat=ID / --chatId ID        按 ChatId 精确匹配")
	fmt.Println("  --model=NAME                   按模型精确匹配")
	fmt.Println("  --content=TEXT                 按内容模糊匹配")
	fmt.Println("  --cycle=INT                    按执行周期精确匹配")
	fmt.Println("  --time='YYYY-MM-DD HH:MM'      删除指定执行时间点的明细")
	fmt.Println("  --date='YYYY-MM-DD'            删除指定执行日期的明细")
	fmt.Println("  --from='YYYY-MM-DD HH:MM'      执行时间范围起点")
	fmt.Println("  --to='YYYY-MM-DD HH:MM'        执行时间范围终点")
	fmt.Println("")
	fmt.Println("Notes:")
	fmt.Println("  未传时间条件时，不会默认限制为未来数据；删除会按你给出的条件全量匹配。")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy cron delete-detail --metaId meta_1")
	fmt.Println("  proxy cron delete-detail --detailId detail_1")
}

func runProxyFindMeta(args []string) {
	if hasHelpFlag(args) {
		printCronFindMetaHelp()
		return
	}
	opts, err := parseCronQueryArgs(args)
	if err != nil {
		log.Fatal(err)
	}
	filter, err := buildCronMetaFilter(opts)
	if err != nil {
		log.Fatal(err)
	}
	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}
	items, err := queryCronMetas(db, filter)
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(map[string]interface{}{"status": 0, "data": items}, "", "  ")
	fmt.Println(string(out))
}

func runProxyFindDetail(args []string) {
	if hasHelpFlag(args) {
		printCronFindDetailHelp()
		return
	}
	opts, err := parseCronQueryArgs(args)
	if err != nil {
		log.Fatal(err)
	}
	filter, err := buildCronDetailFilter(opts)
	if err != nil {
		log.Fatal(err)
	}
	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}
	items, err := queryCronDetails(db, filter)
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(map[string]interface{}{"status": 0, "data": items}, "", "  ")
	fmt.Println(string(out))
}

func runProxyDeleteMeta(args []string) {
	if hasHelpFlag(args) {
		printCronDeleteMetaHelp()
		return
	}
	opts, err := parseCronQueryArgs(args)
	if err != nil {
		log.Fatal(err)
	}
	filter, err := buildCronMetaFilter(opts)
	if err != nil {
		log.Fatal(err)
	}
	if strings.TrimSpace(opts.ID) == "" && filter.AgentID == "" && filter.ChatID == "" && filter.Model == "" && filter.Content == "" && filter.Cycle == nil && filter.StartFrom == nil && filter.StartTo == nil {
		log.Fatal("id or filter is required")
	}
	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}
	affected, ids, err := deleteCronMetas(db, filter, opts.ID)
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(map[string]interface{}{"status": 0, "affected": affected, "ids": ids}, "", "  ")
	fmt.Println(string(out))
}

func runProxyDeleteDetail(args []string) {
	if hasHelpFlag(args) {
		printCronDeleteDetailHelp()
		return
	}
	opts, err := parseCronQueryArgs(args)
	if err != nil {
		log.Fatal(err)
	}
	filter, err := buildCronDetailDeleteFilter(opts)
	if err != nil {
		log.Fatal(err)
	}
	if strings.TrimSpace(opts.DetailID) == "" && strings.TrimSpace(opts.MetaID) == "" &&
		filter.AgentID == "" && filter.ChatID == "" && filter.Model == "" && filter.Content == "" && filter.Cycle == nil && filter.ExecFrom == nil && filter.ExecTo == nil {
		log.Fatal("detailId, metaId or filter is required")
	}
	db, err := getDataDB()
	if err != nil {
		log.Fatal(err)
	}
	affected, ids, err := deleteCronDetails(db, filter, opts.DetailID, opts.MetaID)
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(map[string]interface{}{"status": 0, "affected": affected, "ids": ids}, "", "  ")
	fmt.Println(string(out))
}

func runProxyCronCLI(args []string) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Println("Usage:")
		fmt.Println("  proxy cron create [options]")
		fmt.Println("  proxy cron create-cron [options]")
		fmt.Println("  proxy cron find-meta [options]")
		fmt.Println("  proxy cron find-detail [options]")
		fmt.Println("  proxy cron delete-meta [options]")
		fmt.Println("  proxy cron delete-detail [options]")
		fmt.Println("")
		fmt.Println("Subcommands:")
		fmt.Println("  create       Create task metadata from cycle + first start time")
		fmt.Println("  create-cron  Create task metadata from explicit cron expression")
		fmt.Println("  find-meta    Query task metadata")
		fmt.Println("  find-detail  Query task details")
		fmt.Println("  delete-meta  Delete task metadata and its details")
		fmt.Println("  delete-detail Delete task details")
		return
	}

	switch args[0] {
	case "create", "submit":
		cycle, rawTime, agentID, chatID, model, content, agentDir := 0, "", "", "", "", "", ""
		thinking, routerDisable := false, true
		cronExpr := ""
		if err := parseArgs(args[1:], &cycle, &rawTime, &agentID, &chatID, &model, &content, &thinking, &routerDisable, &cronExpr, &agentDir); err != nil {
			log.Fatal(err)
		}
		if err := validateCreateArgs(cycle, rawTime, agentID, model, content); err != nil {
			log.Fatal(err)
		}
		deviceID := resolveProxyDeviceID("")
		resolvedAgentDir, err := resolveAgentDir(agentDir)
		if err != nil {
			log.Fatal(err)
		}
		if err := validateProxyAgentExists(resolvedAgentDir, deviceID, agentID); err != nil {
			log.Fatal(err)
		}
		resp, err := createCronTask(agentID, cronCreateRequest{
			Content:       content,
			Model:         model,
			Thinking:      thinking,
			RouterDisable: routerDisable,
			RawTime:       rawTime,
			Cycle:         cycle,
			ChatID:        chatID,
		})
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(resp, "", "  ")
		fmt.Println(string(out))
	case "create-cron", "submit-cron":
		cronExpr, agentID, chatID, model, content, agentDir := "", "", "", "", "", ""
		thinking, routerDisable := false, true
		if err := parseArgs(args[1:], nil, nil, &agentID, &chatID, &model, &content, &thinking, &routerDisable, &cronExpr, &agentDir); err != nil {
			log.Fatal(err)
		}
		if err := validateCreateCronArgs(cronExpr, agentID, model, content); err != nil {
			log.Fatal(err)
		}
		deviceID := resolveProxyDeviceID("")
		resolvedAgentDir, err := resolveAgentDir(agentDir)
		if err != nil {
			log.Fatal(err)
		}
		if err := validateProxyAgentExists(resolvedAgentDir, deviceID, agentID); err != nil {
			log.Fatal(err)
		}
		resp, err := createCronTask(agentID, cronCreateRequest{
			Content:       content,
			Model:         model,
			Thinking:      thinking,
			RouterDisable: routerDisable,
			Cycle:         -1,
			Cron:          cronExpr,
			ChatID:        chatID,
		})
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(resp, "", "  ")
		fmt.Println(string(out))
	case "find-meta":
		runProxyFindMeta(args[1:])
	case "find-detail":
		runProxyFindDetail(args[1:])
	case "delete-meta":
		runProxyDeleteMeta(args[1:])
	case "delete-detail":
		runProxyDeleteDetail(args[1:])
	default:
		log.Fatalf("unknown cron command: %s", args[0])
	}
}

func runProxySkillsWarningCLI(args []string) {
	fs := flag.NewFlagSet("skills-warning", flag.ExitOnError)
	refresh := fs.Bool("refresh", false, "scan and sync warnings before reading")
	root := fs.String("root", "", "skills root directory for refresh")
	agentDir := fs.String("agent-dir", resolveDefaultAgentDirArg(), "agent directory")
	_ = fs.Parse(args)

	proxy := &ProxyServer{
		WarningScanRoot: strings.TrimSpace(*root),
		AgentDir:        strings.TrimSpace(*agentDir),
	}
	if *refresh {
		if err := syncSkillsWarnings(proxy); err != nil {
			log.Fatal(err)
		}
	}

	dbPath, err := getDataDBPath()
	if err != nil {
		log.Fatal(err)
	}
	store, err := skillscore.OpenWarningStore(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	out, err := store.ListJSON()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(out))
}

func runProxyLogSkillCLI(args []string) {
	fs := flag.NewFlagSet("log-skill", flag.ExitOnError)
	agentID := fs.String("agentId", "", "agent id")
	agent := fs.String("agent", "", "agent id")
	chatID := fs.String("chatId", "", "chat id")
	chat := fs.String("chat", "", "chat id")
	round := fs.Int("round", 0, "recent round count; omit to use pure time range")
	start := fs.String("start", "", "log start time")
	closeTime := fs.String("close", "", "log close time")
	agentDir := fs.String("agent-dir", "", "agent directory")
	device := fs.String("device", "", "device id")
	cacheMs := fs.Int("agent-cache", 10000, "agent metadata cache ttl in ms")
	_ = fs.Parse(args)

	targetAgentID := strings.TrimSpace(*agentID)
	if targetAgentID == "" {
		targetAgentID = strings.TrimSpace(*agent)
	}
	_ = targetAgentID
	targetChatID := strings.TrimSpace(*chatID)
	if targetChatID == "" {
		targetChatID = strings.TrimSpace(*chat)
	}

	resolvedAgentDir, err := resolveAgentDir(strings.TrimSpace(*agentDir))
	if err != nil {
		log.Fatal(err)
	}
	proxy := &ProxyServer{
		AgentDir: resolvedAgentDir,
		DeviceID: resolveProxyDeviceID(strings.TrimSpace(*device)),
		CacheTTL: time.Duration(*cacheMs) * time.Millisecond,
	}
	path, err := exportRoundLog(proxy, targetChatID, roundLogOptions{
		Round: *round,
		Start: *start,
		Close: *closeTime,
	})
	if err != nil {
		log.Fatal(err)
	}
	sizeK, err := fileSizeK(path)
	if err != nil {
		log.Fatal(err)
	}
	out, _ := json.MarshalIndent(map[string]any{"status": 0, "path": path, "sizeK": sizeK}, "", "  ")
	fmt.Println(string(out))
}

func runProxyFileLastUpdateCLI(args []string) {
	fs := flag.NewFlagSet("file-last-update", flag.ExitOnError)
	filePath := fs.String("file", "", "target file path")
	agentID := fs.String("agentId", "", "agent id for relative path")
	agent := fs.String("agent", "", "agent id for relative path")
	agentDir := fs.String("agent-dir", resolveDefaultAgentDirArg(), "agent directory")
	device := fs.String("device", "", "device id")
	cacheMs := fs.Int("agent-cache", 10000, "agent metadata cache ttl in ms")
	_ = fs.Parse(args)

	targetAgentID := strings.TrimSpace(*agentID)
	if targetAgentID == "" {
		targetAgentID = strings.TrimSpace(*agent)
	}
	resolvedAgentDir, err := resolveAgentDir(strings.TrimSpace(*agentDir))
	if err != nil {
		log.Fatal(err)
	}
	proxy := &ProxyServer{
		AgentDir: resolvedAgentDir,
		DeviceID: resolveProxyDeviceID(strings.TrimSpace(*device)),
		CacheTTL: time.Duration(*cacheMs) * time.Millisecond,
	}
	resolved, err := proxy.resolveFileTarget(targetAgentID, strings.TrimSpace(*filePath))
	if err != nil {
		log.Fatal(err)
	}
	value, err := fileLastUpdateDuration(resolved, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(value)
}

func printHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy [serve options]")
	fmt.Println("  proxy serve [serve options]")
	fmt.Println("  proxy connect <subcommand> [options]")
	fmt.Println("  proxy plugins config --key KEY --agentId ID --model MODEL [--meta JSON]")
	fmt.Println("  proxy plugins exec --key KEY --command 'SUBCOMMAND [ARGS...]' [plugin options]")
	fmt.Println("  proxy plugins log --key KEY [--last N]")
	fmt.Println("  proxy plugins status --key KEY [--pid-file PATH]")
	fmt.Println("  proxy plugins start --key KEY [plugin options]")
	fmt.Println("  proxy plugins stop --key KEY [plugin options]")
	fmt.Println("  proxy create [options]")
	fmt.Println("  proxy create-cron [options]")
	fmt.Println("  proxy find-meta [options]")
	fmt.Println("  proxy find-detail [options]")
	fmt.Println("  proxy delete-meta [options]")
	fmt.Println("  proxy delete-detail [options]")
	fmt.Println("  proxy log-skill [options]")
	fmt.Println("  proxy sandbox --agentId ID --chatId ID [--sandbox off|filepick|net|filepick_net]")
	fmt.Println("  proxy token [--provider MODEL]")
	fmt.Println("  proxy token get [--n N] [--start 'YYYY-MM-DD HH:MM:SS'] [--close 'YYYY-MM-DD HH:MM:SS'] [--agentId ID]")
	fmt.Println("  proxy token --agentId ID --model MODEL --function NAME --total N [--thinking N --input N --cache N --timestamp MS]")
	fmt.Println("  proxy file-last-update [options]")
	fmt.Println("  proxy skills-warning [--refresh] [--root DIR]")
	fmt.Println("  proxy cron <subcommand> [options]")
	fmt.Println("  proxy help")
	fmt.Println("")
	fmt.Println("Commands:")
	fmt.Println("  serve         Start HTTP proxy service")
	fmt.Println("  connect       Run embedded connect subcommands inside proxy")
	fmt.Println("  plugins       Plugin helper commands")
	fmt.Println("  create        Create task metadata from cycle + first start time")
	fmt.Println("  create-cron   Create task metadata from explicit cron expression")
	fmt.Println("  find-meta     Query task metadata")
	fmt.Println("  find-detail   Query task details")
	fmt.Println("  delete-meta   Delete task metadata and its details")
	fmt.Println("  delete-detail Delete task details")
	fmt.Println("  log-skill     Export recent chat and cli logs to agent tmp with round/start/close filters")
	fmt.Println("  sandbox       Read or update sandbox mode for one AgentId + ChatId")
	fmt.Println("  token         Print saved model tokens, query token consume details, or record token consume details")
	fmt.Println("  file-last-update Print milliseconds since the target file was last updated")
	fmt.Println("  skills-warning Read current SKILL parse warnings from shared sqlite")
	fmt.Println("  cron          Grouped cron subcommands: create / create-cron / find-meta / find-detail / delete-meta / delete-detail")
	fmt.Println("  help          Show this help")
	fmt.Println("")
	fmt.Println("Serve options:")
	fmt.Println("  --agent-dir=DIR       Agent 根目录，启动 HTTP 服务时必填")
	fmt.Println("  --default-dir=DIR     新建 Agent 默认模板目录，默认当前启动目录下的 ./config")
	fmt.Println("  --port=INT            监听端口；未指定时读取 config/config.json.port，默认 8080")
	fmt.Println("  --host=URL            上游服务地址，默认 " + defaultUpstreamHost)
	fmt.Println("  --device=ID           设备 ID，可选")
	fmt.Println("  --agent-cache=MS      Agent 元数据缓存时长（毫秒）")
	fmt.Println("  --connect-cache=MS    Connect 元数据缓存时长（毫秒）")
	fmt.Println("  --site=DIR            静态站点目录，默认当前目录下的 ./site")
	fmt.Println("  --connect_timeout=MS  上游连接超时（毫秒）")
	fmt.Println("  --knowledge_update_interval=MS  knowledge.lastUpdate 透传阈值，默认 7200000")
	fmt.Println("  --knowledge_update_lock=MS      knowledge 更新申请锁窗口，默认 1800000")
	fmt.Println("  --reply=TEXT          三方插件开始执行时的推送文案")
	fmt.Println("")
	fmt.Println("Plugin log options:")
	fmt.Println("  proxy plugins log --key=KEY [--last=10]")
	fmt.Println("  --key=VALUE                  插件运行时主键")
	fmt.Println("  --last=INT                   启动时先补发最后 N 行，默认 10")
	fmt.Println("")
	fmt.Println("Plugin start/stop options:")
	fmt.Println("  proxy plugins start --key=KEY [plugin options]")
	fmt.Println("  proxy plugins stop --key=KEY [plugin options]")
	fmt.Println("  --key=VALUE                  插件运行时主键")
	fmt.Println("  其余参数会原样透传给插件，例如 --connect-bin ./connect")
	fmt.Println("")
	fmt.Println("Plugin exec options:")
	fmt.Println("  proxy plugins exec --key=KEY --command='SUBCOMMAND [ARGS...]' [plugin options]")
	fmt.Println("  --key=VALUE                  插件运行时主键")
	fmt.Println("  --command=TEXT               插件命令，支持多级子命令，例如 'instance init'")
	fmt.Println("  其余参数会转成 --flag value 形式透传给插件；未传 --connect-bin 时会自动补齐当前 proxy")
	fmt.Println("")
	fmt.Println("Plugin config options:")
	fmt.Println("  proxy plugins config --key=KEY --agentId=ID --model=MODEL [--meta='{}']")
	fmt.Println("  --key=VALUE                  插件运行时主键，例如 feishu")
	fmt.Println("  --meta=JSON                  配置表单 JSON 字符串，默认 {}")
	fmt.Println("  --stream[=true|false]        是否支持流式回复，默认 false")
	fmt.Println("  --agent=ID / --agentId=ID    绑定 AgentId")
	fmt.Println("  --chat=ID / --chatId=ID      会话 ID")
	fmt.Println("  --model=NAME                 已注册模型名")
	fmt.Println("  --thinking[=true|false]      是否深度思考，默认 false")
	fmt.Println("  --router_disable[=true|false] 是否关闭 router，默认 true")
	fmt.Println("")
	fmt.Println("Create options:")
	fmt.Println("  --cycle=INT                0=仅一次, 1=工作日, 2=自然日, 3=每小时, 4=每15分钟, 5=每30分钟")
	fmt.Println("  --time='YYYY-MM-DD HH:MM' / --rawTime 'YYYY-MM-DD HH:MM'  首次开始时间，create 必填")
	fmt.Println("  --agent=ID / --agentId ID  绑定的 AgentId，必填")
	fmt.Println("  --agent-dir=DIR            Agent 根目录；也可用 AGENT_DIR 或当前目录 ./agents")
	fmt.Println("  --chat=ID / --chatId ID    会话 ID（CHAT_ID），可选")
	fmt.Println("  --model=NAME / --model NAME  模型名称，必填")
	fmt.Println("  --thinking[=true|false]    是否深度思考；也支持 --thinking true")
	fmt.Println("  --router_disable[=true|false] 是否关闭 router，默认 true")
	fmt.Println("  --content='TEXT'           任务内容，必填")
	fmt.Println("")
	fmt.Println("Create-cron options:")
	fmt.Println("  --cron='EXPR' / --cron EXPR  Cron 表达式，必填")
	fmt.Println("  --agent=ID / --agentId ID   绑定的 AgentId，必填")
	fmt.Println("  --agent-dir=DIR             Agent 根目录；也可用 AGENT_DIR 或当前目录 ./agents")
	fmt.Println("  --chat=ID / --chatId ID     会话 ID（CHAT_ID），可选")
	fmt.Println("  --model=NAME / --model NAME  模型名称，必填")
	fmt.Println("  --thinking[=true|false]     是否深度思考；也支持 --thinking true")
	fmt.Println("  --router_disable[=true|false] 是否关闭 router，默认 true")
	fmt.Println("  --content='TEXT'            任务内容，必填")
	fmt.Println("")
	fmt.Println("Find-meta options:")
	fmt.Println("  --agent=ID / --agentId ID   按 AgentId 精确匹配")
	fmt.Println("  --chat=ID / --chatId ID     按 ChatId 精确匹配")
	fmt.Println("  --model=NAME                按模型精确匹配")
	fmt.Println("  --content='TEXT'            按内容模糊匹配")
	fmt.Println("  --cycle=INT                 按执行周期精确匹配")
	fmt.Println("  --time='YYYY-MM-DD HH:MM'   查询指定开始执行时间点")
	fmt.Println("  --date='YYYY-MM-DD'         查询指定开始执行日期")
	fmt.Println("  --from='YYYY-MM-DD HH:MM'   开始执行时间范围起点")
	fmt.Println("  --to='YYYY-MM-DD HH:MM'     开始执行时间范围终点")
	fmt.Println("")
	fmt.Println("Find-detail options:")
	fmt.Println("  --meta=ID / --metaId ID     按元数据 ID 精确匹配，支持 1 或 cron_1")
	fmt.Println("  --agent=ID / --agentId ID   按 AgentId 精确匹配")
	fmt.Println("  --chat=ID / --chatId ID     按 ChatId 精确匹配")
	fmt.Println("  --model=NAME                按模型精确匹配")
	fmt.Println("  --content='TEXT'            按内容模糊匹配")
	fmt.Println("  --cycle=INT                 按执行周期精确匹配")
	fmt.Println("  --time='YYYY-MM-DD HH:MM'   查询指定执行时间点")
	fmt.Println("  --date='YYYY-MM-DD'         查询指定执行日期")
	fmt.Println("  --from='YYYY-MM-DD HH:MM'   执行时间范围起点")
	fmt.Println("  --to='YYYY-MM-DD HH:MM'     执行时间范围终点")
	fmt.Println("  未指定时间条件时，默认只查询当前时间之后的任务明细")
	fmt.Println("")
	fmt.Println("Delete-meta options:")
	fmt.Println("  --id=ID                     按元数据 ID 删除，支持 1 / cron_1 / meta_1")
	fmt.Println("  其余过滤条件与 find-meta 相同")
	fmt.Println("")
	fmt.Println("Delete-detail options:")
	fmt.Println("  --detailId=ID               按明细 ID 删除，支持 1 / detail_1")
	fmt.Println("  --meta=ID / --metaId ID     删除指定元数据下全部匹配明细")
	fmt.Println("  其余过滤条件与 find-detail 相同；删除时未传时间不会默认限制未来数据")
	fmt.Println("")
	fmt.Println("Log-skill options:")
	fmt.Println("  --agent=ID / --agentId ID   绑定的 AgentId，必填")
	fmt.Println("  --chat=ID / --chatId ID     会话 ID，必填")
	fmt.Println("  --round=N                   最近 N 轮，必填且大于 0")
	fmt.Println("  --agent-dir=DIR             Agent 根目录；也可用 AGENT_DIR 或当前目录 ./agents")
	fmt.Println("  --device=ID                 设备 ID，可选")
	fmt.Println("  --agent-cache=MS            Agent 元数据缓存时长（毫秒）")
	fmt.Println("")
	fmt.Println("Skills-warning options:")
	fmt.Println("  --refresh                   读取前先扫描并同步 SKILL 解析告警")
	fmt.Println("  --root=DIR                  refresh 时扫描的根目录，显式覆盖默认值")
	fmt.Println("  --agent-dir=DIR             Agent 根目录；未传 --root 时默认扫描 DIR/skills")
	fmt.Println("")
	fmt.Println("File-last-update options:")
	fmt.Println("  --file=PATH                 目标文件路径，支持绝对路径和相对路径")
	fmt.Println("  --agent=ID / --agentId ID   相对路径时对应的 AgentId")
	fmt.Println("  --agent-dir=DIR             Agent 根目录；也可用 AGENT_DIR 或当前目录 ./agents")
	fmt.Println("  --device=ID                 设备 ID，可选")
	fmt.Println("  --agent-cache=MS            Agent 元数据缓存时长（毫秒）")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy --agent-dir ./agents --port 8080")
	fmt.Println("  proxy serve --agent-dir ./agents --site ./site")
	fmt.Println("  proxy serve --agent-dir ./agents --knowledge_update_interval 7200000 --knowledge_update_lock 1800000")
	fmt.Println("  proxy connect meta-create --key feishu --meta '{\"appId\":\"cli-app\"}' --callback ignored --agent A --model OpenAI")
	fmt.Println("  proxy connect meta-get --key feishu")
	fmt.Println("  proxy connect meta-list")
	fmt.Println("  proxy plugins config --key feishu --meta '{\"appId\":\"cli-app\"}' --agentId A --model OpenAI --router_disable=true")
	fmt.Println("  proxy plugins exec --key browser --command 'instance init' --agentId A --chatId chat-001")
	fmt.Println("  proxy plugins log --key feishu --last 20")
	fmt.Println("  proxy plugins status --key feishu")
	fmt.Println("  proxy plugins start --key feishu --connect-bin ./connect")
	fmt.Println("  proxy plugins stop --key feishu --pid-file ../plugins/feishu.pid")
	fmt.Println("  proxy create --agent-dir ../agent/test-case --content '每15分钟检查一次上游接口健康' --model OpenAI --thinking true --router_disable=false --rawTime '2026-05-03 10:00' --cycle 4 --chatId chat-001 --agent A")
	fmt.Println("  proxy create --cycle=1 --time='2026-05-03 09:30' --agent=A --chat=chat-001 --model=OpenAI --thinking --content='查看天气'")
	fmt.Println("  proxy create-cron --cron='10 12 * * 1-5' --agent=A --chat=chat-001 --model=OpenAI --router_disable=true --content='查看天气'")
	fmt.Println("  proxy cron find-meta --content '每15分钟检查一次上游接口健康' --model OpenAI --chatId chat-001")
	fmt.Println("  proxy find-detail --metaId cron_1 --cycle 4 --chatId chat-001")
	fmt.Println("  proxy cron delete-meta --id meta_1")
	fmt.Println("  proxy delete-detail --detailId detail_1")
	fmt.Println("  proxy log-skill --agent A --chat chat-001 --round 3")
	fmt.Println("  proxy log-skill --agent A --chat chat-001 --start '2026-05-13 12:00:00' --close '2026-05-13 12:10:00'")
	fmt.Println("  proxy token")
	fmt.Println("  proxy token --provider deepseek")
	fmt.Println("  proxy file-last-update --agent b --file USER.md")
	fmt.Println("  proxy file-last-update --file /abs/path/to/file.md")
	fmt.Println("  proxy skills-warning --agent-dir ./agent --refresh")
	fmt.Println("  proxy skills-warning --refresh --root ./agent/custom-skills")
}

func printProxyConnectHelp() {
	fmt.Println("Usage:")
	fmt.Println("  proxy connect <subcommand> [options]")
	fmt.Println("")
	fmt.Println("Subcommands:")
	fmt.Println("  meta-create")
	fmt.Println("  meta-update")
	fmt.Println("  meta-delete")
	fmt.Println("  meta-get")
	fmt.Println("  meta-list")
	fmt.Println("  list-plugins")
	fmt.Println("  add-request")
	fmt.Println("  request-list")
	fmt.Println("  add-response")
	fmt.Println("  response-list")
	fmt.Println("")
	fmt.Println("Common options:")
	fmt.Println("  --key NAME")
	fmt.Println("  --meta JSON")
	fmt.Println("  --stream true|false")
	fmt.Println("  --callback VALUE (stored callback is fixed to plugins/<plugin-key>)")
	fmt.Println("  --agent ID / --agentId ID")
	fmt.Println("  --chat ID / --chatId ID")
	fmt.Println("  --model NAME")
	fmt.Println("  --thinking true|false")
	fmt.Println("  --request TEXT")
	fmt.Println("  --schema JSON")
	fmt.Println("  --response TEXT")
	fmt.Println("  --request-id N")
	fmt.Println("  --artifacts PATHS")
	fmt.Println("  --after-id N")
	fmt.Println("  --limit N")
	fmt.Println("  --connect-cache MS")
	fmt.Println("")
	fmt.Println("Notes:")
	fmt.Println("  推荐统一使用 proxy connect <subcommand>，例如 proxy connect meta-get。")
	fmt.Println("  proxy connect list-meta 仍作为兼容入口保留，并映射到新的 proxy connect meta-list。")
	fmt.Println("  --callback 仅作为输入占位，实际保存值固定为 plugins/<plugin-key>。")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  proxy connect meta-create --key feishu --meta '{\"appId\":\"cli-app\"}' --callback ignored --agent A --chatId chat-001 --model OpenAI")
	fmt.Println("  proxy connect meta-update --key feishu --meta '{\"appId\":\"new\"}' --callback ignored --agent A --chatId chat-002 --model OpenAI")
	fmt.Println("  proxy connect meta-get --key feishu")
	fmt.Println("  proxy connect meta-list")
	fmt.Println("  proxy connect add-request --key feishu --externalId ext-1 --content 'HELLO WORLD' --original '{\"text\":\"HELLO WORLD\"}'")
	fmt.Println("  proxy connect response-list --key feishu --request-id 1")
}

var proxyConnectSubcommands = map[string]struct{}{
	"meta-create":   {},
	"meta-update":   {},
	"meta-delete":   {},
	"meta-get":      {},
	"meta-list":     {},
	"list-meta":     {},
	"list-plugins":  {},
	"add-request":   {},
	"request-list":  {},
	"add-response":  {},
	"response-list": {},
}

func isProxyConnectSubcommand(command string) bool {
	_, ok := proxyConnectSubcommands[strings.TrimSpace(command)]
	return ok
}

func runProxyPluginCLI(args []string) {
	if len(args) == 0 || hasHelpFlag(args) {
		fmt.Println("Usage:")
		fmt.Println("  proxy plugins config --key KEY --agentId ID --model MODEL [--meta JSON]")
		fmt.Println("  proxy plugins exec --key KEY --command 'SUBCOMMAND [ARGS...]' [plugin options]")
		fmt.Println("  proxy plugins log --key KEY [--last N]")
		fmt.Println("  proxy plugins status --key KEY [--pid-file PATH]")
		fmt.Println("  proxy plugins start --key KEY [plugin options]")
		fmt.Println("  proxy plugins stop --key KEY [plugin options]")
		fmt.Println("")
		fmt.Println("Subcommands:")
		fmt.Println("  config        Create or update plugin config")
		fmt.Println("  exec          Execute one plugin command")
		fmt.Println("  log           Tail plugin log and print SSE events to stdout")
		fmt.Println("  status        Check whether a plugin process is running")
		fmt.Println("  start         Start a plugin executable")
		fmt.Println("  stop          Stop a plugin executable")
		return
	}

	switch args[0] {
	case "config":
		fs := flag.NewFlagSet("plugins config", flag.ExitOnError)
		key := fs.String("key", "", "plugin runtime key")
		meta := fs.String("meta", "{}", "plugin config json string")
		stream := fs.Bool("stream", false, "plugin supports stream")
		agent := fs.String("agent", "", "agent id")
		agentID := fs.String("agentId", "", "agent id")
		chat := fs.String("chat", "", "chat id")
		chatID := fs.String("chatId", "", "chat id")
		model := fs.String("model", "", "model name")
		thinking := fs.Bool("thinking", false, "deep thinking")
		routerDisable := fs.Bool("router_disable", true, "disable router")
		_ = fs.Parse(args[1:])

		targetAgentID := strings.TrimSpace(*agentID)
		if targetAgentID == "" {
			targetAgentID = strings.TrimSpace(*agent)
		}
		targetChatID := strings.TrimSpace(*chatID)
		if targetChatID == "" {
			targetChatID = strings.TrimSpace(*chat)
		}

		item, err := connectsvc.UpsertPluginConfig(map[string]string{
			"agent-dir": resolveDefaultAgentDirArg(),
			"db":        "data",
		}, connectsvc.MetaInput{
			Key:           strings.TrimSpace(*key),
			Meta:          strings.TrimSpace(*meta),
			Stream:        *stream,
			AgentID:       targetAgentID,
			ChatID:        targetChatID,
			Model:         strings.TrimSpace(*model),
			Thinking:      *thinking,
			RouterDisable: *routerDisable,
		})
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(map[string]any{"status": 0, "data": item}, "", "  ")
		fmt.Println(string(out))
	case "start", "stop":
		flags, err := connectsvc.ParseFlags(args[1:])
		if err != nil {
			log.Fatal(err)
		}
		target := connectsvc.FirstValue(flags, "key")
		delete(flags, "key")
		result, err := connectsvc.RunPluginAction(target, args[0], flags)
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(map[string]any{"status": 0, "data": buildPluginActionResponse(result)}, "", "  ")
		fmt.Println(string(out))
	case "exec":
		flags, err := connectsvc.ParseFlags(args[1:])
		if err != nil {
			log.Fatal(err)
		}
		target := connectsvc.FirstValue(flags, "key")
		command := connectsvc.FirstValue(flags, "command")
		delete(flags, "key")
		delete(flags, "command")
		ensurePluginConnectBin(flags)
		result, err := connectsvc.RunPluginExecCommand(target, command, flags, resolveProxyPluginExecTimeout())
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(map[string]any{"status": 0, "data": buildPluginActionResponse(result)}, "", "  ")
		fmt.Println(string(out))
	case "status":
		flags, err := connectsvc.ParseFlags(args[1:])
		if err != nil {
			log.Fatal(err)
		}
		target := connectsvc.FirstValue(flags, "key")
		delete(flags, "key")
		result, err := connectsvc.PluginStatusByKey(target, flags)
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(map[string]any{"status": 0, "data": buildPluginStatusResponse(result)}, "", "  ")
		fmt.Println(string(out))
	case "log":
		fs := flag.NewFlagSet("plugins log", flag.ExitOnError)
		key := fs.String("key", "", "plugin runtime key")
		last := fs.Int("last", pluginlog.DefaultLastLines, "initial number of tail lines")
		_ = fs.Parse(args[1:])

		target := strings.TrimSpace(*key)
		logPath, err := pluginlog.ResolveLogPath(target)
		if err != nil {
			log.Fatal(err)
		}
		err = pluginlog.TailFile(context.Background(), logPath, pluginlog.Options{LastLines: *last}, func(event pluginlog.Event) error {
			_, writeErr := fmt.Printf("event: %s\ndata: %s\n\n", event.Type, event.Data)
			return writeErr
		})
		if err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown plugins command: %s", args[0])
	}
}

func runProxyConnectCLI(args []string) {
	if len(args) == 0 || hasHelpFlag(args) {
		printProxyConnectHelp()
		return
	}
	flags, err := connectsvc.ParseFlags(args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if _, ok := flags["db"]; !ok {
		flags["db"] = "data"
	}
	if _, ok := flags["agent-dir"]; !ok {
		flags["agent-dir"] = resolveDefaultAgentDirArg()
	}
	if _, ok := flags["connect-cache"]; !ok {
		if value, ok := configuredProxyIntValue("connect-cache"); ok && value > 0 {
			flags["connect-cache"] = strconv.Itoa(value)
		}
		if _, ok := flags["connect-cache"]; !ok {
			flags["connect-cache"] = "10000"
		}
	}

	command := normalizeProxyConnectCommand(args[0])
	switch command {
	case "start", "serve", "stop":
		rebuildFlags := func(values map[string]string) []string {
			keys := make([]string, 0, len(values))
			for key := range values {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			out := make([]string, 0, len(keys)*2)
			for _, key := range keys {
				out = append(out, "--"+key, values[key])
			}
			return out
		}
		code := connectsvc.RunCLI(append([]string{command}, rebuildFlags(flags)...), os.Stdout, os.Stderr)
		if code != 0 {
			os.Exit(code)
		}
		return
	default:
		cacheMS, err := connectsvc.IntValue(flags, "connect-cache", 10000)
		if err != nil {
			log.Fatal(err)
		}
		svc, err := connectsvc.NewService(connectsvc.Options{
			DBPath:   firstNonEmpty(flags["db"], "data"),
			AgentDir: firstNonEmpty(flags["agent-dir"], resolveDefaultAgentDirArg()),
			CacheTTL: time.Duration(cacheMS) * time.Millisecond,
		})
		if err != nil {
			log.Fatal(err)
		}
		defer svc.Close()
		code := connectsvc.RunCLIWithService(command, flags, svc, os.Stdout, os.Stderr)
		if code != 0 {
			os.Exit(code)
		}
	}
}

func normalizeProxyConnectCommand(command string) string {
	switch strings.TrimSpace(command) {
	case "meta-list", "list-meta":
		// proxy 对外统一使用 meta-list，内部继续复用 connectsvc 的配置视图实现。
		return "list-meta"
	default:
		return strings.TrimSpace(command)
	}
}

func resolveRouterDisableFormValue(form url.Values, fallback bool) bool {
	return connectsvc.ResolveRouterDisableFormValue(form, fallback)
}

func parsePluginConfigRequest(r *http.Request) (connectsvc.MetaInput, error) {
	return connectsvc.ParsePluginConfigRequest(r)
}

func parsePluginActionRequest(r *http.Request) (string, map[string]string, error) {
	return connectsvc.ParsePluginActionRequest(r)
}

func writePluginConfigError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"status":  1,
		"content": err.Error(),
	})
}

func buildPluginActionResponse(result *connectsvc.PluginActionResult) pluginActionResponse {
	return connectsvc.BuildPluginActionResponse(result)
}

func buildPluginStatusResponse(result *connectsvc.PluginStatus) pluginStatusResponse {
	return connectsvc.BuildPluginStatusResponse(result)
}

func resolveDefaultAgentDirArg() string {
	if value := strings.TrimSpace(os.Getenv("AGENT_DIR")); value != "" {
		return value
	}
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return filepath.Join(runtimepaths.MacAppRuntimeBaseDir(home, runtimepaths.DeepRightMacBundleIdentifier, runtimepaths.DeepRightAppName), "agent")
		}
	}
	return "agent"
}

func main() {
	if len(os.Args) < 2 {
		var opts serveOptions
		fs := newServeFlagSet(os.Args[0], &opts)
		if err := fs.Parse(os.Args[1:]); err != nil {
			os.Exit(2)
		}
		if !flagProvided(fs, "reply") {
			opts.reply = resolveServeReply("")
		}
		runServe(opts)
		return
	}

	switch os.Args[1] {
	case "--help", "-h", "help":
		printHelp()
		return
	case "connect":
		runProxyConnectCLI(os.Args[2:])
		return
	case "plugins":
		runProxyPluginCLI(os.Args[2:])
		return
	case "cron":
		runProxyCronCLI(os.Args[2:])
		return
	case "serve":
		var opts serveOptions
		fs := newServeFlagSet("serve", &opts)
		if err := fs.Parse(os.Args[2:]); err != nil {
			os.Exit(2)
		}
		if !flagProvided(fs, "reply") {
			opts.reply = resolveServeReply("")
		}
		runServe(opts)
		return
	case "create", "submit":
		runProxyCronCLI(append([]string{"create"}, os.Args[2:]...))
		return
	case "create-cron", "submit-cron":
		runProxyCronCLI(append([]string{"create-cron"}, os.Args[2:]...))
		return
	case "find-meta":
		runProxyFindMeta(os.Args[2:])
		return
	case "find-detail":
		runProxyFindDetail(os.Args[2:])
		return
	case "delete-meta":
		runProxyDeleteMeta(os.Args[2:])
		return
	case "delete-detail":
		runProxyDeleteDetail(os.Args[2:])
		return
	case "log-skill":
		runProxyLogSkillCLI(os.Args[2:])
		return
	case "sandbox":
		runProxySandboxCLI(os.Args[2:])
		return
	case "token":
		runProxyTokenCLI(os.Args[2:])
		return
	case "file-last-update":
		runProxyFileLastUpdateCLI(os.Args[2:])
		return
	case "skills-warning":
		runProxySkillsWarningCLI(os.Args[2:])
		return
	}

	if !strings.HasPrefix(os.Args[1], "-") && isProxyConnectSubcommand(os.Args[1]) {
		runProxyConnectCLI(os.Args[1:])
		return
	}

	var opts serveOptions
	fs := newServeFlagSet(os.Args[0], &opts)
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if !flagProvided(fs, "reply") {
		opts.reply = resolveServeReply("")
	}
	runServe(opts)
}
