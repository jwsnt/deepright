package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"agent-scanner/agentcore"
	"knowledge/knowledgecore"
)

const (
	proxyPersistentSettingsTable    = "integration_persistent_settings"
	proxySystemEnvironmentKeyPrefix = "system_environment."
	proxySystemEnvironmentCacheTTL  = time.Second
)

var proxySystemEnvironmentCache struct {
	sync.Mutex
	values      map[string]string
	refreshedAt time.Time
	initialized bool
}

var proxySystemEnvironmentKeys = []string{"language", "region", "brand", "model", "timezone"}

func ensureProxyPersistentSettingsTable(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("proxy settings database is not initialized")
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS ` + proxyPersistentSettingsTable + ` (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`)
	return err
}

func proxyPersistentSettingsDBOpen() (*sql.DB, error) {
	appDir := strings.TrimSpace(proxyAppDir())
	if appDir == "" {
		return nil, fmt.Errorf("resolve proxy settings directory failed")
	}
	if absolute, err := filepath.Abs(appDir); err == nil {
		appDir = absolute
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return nil, err
	}
	return knowledgecore.OpenSharedDB(appDir)
}

func currentProxySystemInfo() proxySystemInfo {
	return effectiveProxySystemInfo()
}

func effectiveProxySystemInfo() proxySystemInfo {
	info := detectedProxySystemInfo()
	values := proxySystemEnvironmentOverrides(false)
	if value := values["language"]; value != "" {
		info.language = value
	}
	if value := values["region"]; value != "" {
		info.region = value
	}
	if value := values["brand"]; value != "" {
		info.brand = value
	}
	if value := values["model"]; value != "" {
		info.model = value
	}
	if value := values["timezone"]; value != "" {
		info.timezone = value
	}
	return info
}

func proxySystemEnvironmentOverrides(force bool) map[string]string {
	proxySystemEnvironmentCache.Lock()
	defer proxySystemEnvironmentCache.Unlock()
	if !force && proxySystemEnvironmentCache.initialized && time.Since(proxySystemEnvironmentCache.refreshedAt) < proxySystemEnvironmentCacheTTL {
		return cloneSystemEnvironmentValues(proxySystemEnvironmentCache.values)
	}
	values, err := readProxySystemEnvironmentOverrides()
	if err != nil {
		log.Printf("[env] read persisted system environment failed: %v", err)
		if !proxySystemEnvironmentCache.initialized {
			proxySystemEnvironmentCache.values = map[string]string{}
		}
	} else {
		proxySystemEnvironmentCache.values = values
	}
	proxySystemEnvironmentCache.initialized = true
	proxySystemEnvironmentCache.refreshedAt = time.Now()
	return cloneSystemEnvironmentValues(proxySystemEnvironmentCache.values)
}

func setProxySystemEnvironmentCache(values map[string]string) {
	proxySystemEnvironmentCache.Lock()
	proxySystemEnvironmentCache.values = cloneSystemEnvironmentValues(values)
	proxySystemEnvironmentCache.initialized = true
	proxySystemEnvironmentCache.refreshedAt = time.Now()
	proxySystemEnvironmentCache.Unlock()
}

func readProxySystemEnvironmentOverrides() (map[string]string, error) {
	db, err := proxyPersistentSettingsDBOpen()
	if err != nil {
		return nil, fmt.Errorf("open proxy settings: %w", err)
	}
	if err := ensureProxyPersistentSettingsTable(db); err != nil {
		return nil, fmt.Errorf("initialize proxy settings: %w", err)
	}
	rows, err := db.Query(`SELECT key, value FROM `+proxyPersistentSettingsTable+` WHERE substr(key, 1, ?) = ?`, len(proxySystemEnvironmentKeyPrefix), proxySystemEnvironmentKeyPrefix)
	if err != nil {
		return nil, fmt.Errorf("read system environment settings: %w", err)
	}
	defer rows.Close()
	values := make(map[string]string, len(proxySystemEnvironmentKeys))
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan system environment setting: %w", err)
		}
		key = strings.TrimPrefix(key, proxySystemEnvironmentKeyPrefix)
		if isProxySystemEnvironmentKey(key) {
			if value = strings.TrimSpace(value); value != "" {
				values[key] = value
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read system environment settings: %w", err)
	}
	return values, nil
}

func writeProxySystemEnvironmentOverrides(values map[string]string) error {
	db, err := proxyPersistentSettingsDBOpen()
	if err != nil {
		return fmt.Errorf("open proxy settings: %w", err)
	}
	if err := ensureProxyPersistentSettingsTable(db); err != nil {
		return fmt.Errorf("initialize proxy settings: %w", err)
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin system environment settings update: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM `+proxyPersistentSettingsTable+` WHERE substr(key, 1, ?) = ?`, len(proxySystemEnvironmentKeyPrefix), proxySystemEnvironmentKeyPrefix); err != nil {
		return fmt.Errorf("delete old system environment settings: %w", err)
	}
	for key, value := range values {
		if !isProxySystemEnvironmentKey(key) || strings.TrimSpace(value) == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO `+proxyPersistentSettingsTable+`(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, proxySystemEnvironmentKeyPrefix+key, strings.TrimSpace(value)); err != nil {
			return fmt.Errorf("save system environment setting %s: %w", key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit system environment settings: %w", err)
	}
	return nil
}

func isProxySystemEnvironmentKey(key string) bool {
	switch key {
	case "language", "region", "brand", "model", "timezone":
		return true
	default:
		return false
	}
}

func cloneSystemEnvironmentValues(values map[string]string) map[string]string {
	copyValues := make(map[string]string, len(values))
	for key, value := range values {
		if strings.TrimSpace(value) != "" {
			copyValues[key] = value
		}
	}
	return copyValues
}

func systemEnvironmentInfoValues(info proxySystemInfo) map[string]string {
	values := make(map[string]string, len(proxySystemEnvironmentKeys))
	for key, value := range map[string]string{
		"language": info.language,
		"region":   info.region,
		"brand":    info.brand,
		"model":    info.model,
		"timezone": info.timezone,
	} {
		if value = strings.TrimSpace(value); value != "" {
			values[key] = value
		}
	}
	return values
}

func proxySystemEnvironmentSettings() (map[string]string, map[string]string, map[string]string, error) {
	detected := detectedProxySystemInfo()
	overrides, err := readProxySystemEnvironmentOverrides()
	if err != nil {
		return nil, nil, nil, err
	}
	setProxySystemEnvironmentCache(overrides)
	effective := detected
	if value := overrides["language"]; value != "" {
		effective.language = value
	}
	if value := overrides["region"]; value != "" {
		effective.region = value
	}
	if value := overrides["brand"]; value != "" {
		effective.brand = value
	}
	if value := overrides["model"]; value != "" {
		effective.model = value
	}
	if value := overrides["timezone"]; value != "" {
		effective.timezone = value
	}
	return systemEnvironmentInfoValues(detected), cloneSystemEnvironmentValues(overrides), systemEnvironmentInfoValues(effective), nil
}

func warmProxySystemEnvironment() {
	_ = detectedProxySystemInfo()
	proxySystemEnvironmentOverrides(true)
}

func handleProxySystemEnvironmentSettings() http.HandlerFunc {
	type requestPayload map[string]json.RawMessage
	writeFailure := func(w http.ResponseWriter, status int, err error) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 1, "content": err.Error()})
	}
	writeSettings := func(w http.ResponseWriter) {
		detected, overrides, effective, err := proxySystemEnvironmentSettings()
		if err != nil {
			writeFailure(w, http.StatusInternalServerError, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    0,
			"detected":  detected,
			"overrides": overrides,
			"effective": effective,
		})
	}
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeSettings(w)
		case http.MethodPut:
			data, err := io.ReadAll(io.LimitReader(r.Body, 16*1024+1))
			if err != nil {
				writeFailure(w, http.StatusBadRequest, fmt.Errorf("read environment settings: %w", err))
				return
			}
			if len(data) > 16*1024 {
				writeFailure(w, http.StatusRequestEntityTooLarge, fmt.Errorf("environment settings request is too large"))
				return
			}
			decoder := json.NewDecoder(bytes.NewReader(data))
			var payload requestPayload
			if err := decoder.Decode(&payload); err != nil || payload == nil {
				writeFailure(w, http.StatusBadRequest, fmt.Errorf("environment settings must be a JSON object"))
				return
			}
			if err := decoder.Decode(new(interface{})); err != io.EOF {
				writeFailure(w, http.StatusBadRequest, fmt.Errorf("environment settings must contain one JSON object"))
				return
			}
			values := make(map[string]string, len(payload))
			for key, raw := range payload {
				if !isProxySystemEnvironmentKey(key) {
					writeFailure(w, http.StatusBadRequest, fmt.Errorf("unsupported environment setting: %s", key))
					return
				}
				var value string
				if err := json.Unmarshal(raw, &value); err != nil {
					writeFailure(w, http.StatusBadRequest, fmt.Errorf("environment setting %s must be a string", key))
					return
				}
				if value = strings.TrimSpace(value); value != "" {
					if key == "timezone" {
						if !agentcore.IsValidIANATimezoneID(value) {
							writeFailure(w, http.StatusBadRequest, fmt.Errorf("environment setting timezone must be a valid IANA timezone ID, such as Asia/Shanghai"))
							return
						}
					} else if key != "region" && !isProxySystemEnvironmentValue(value) {
						writeFailure(w, http.StatusBadRequest, fmt.Errorf("environment setting %s must contain only ASCII letters and digits", key))
						return
					}
					values[key] = value
				}
			}
			if err := writeProxySystemEnvironmentOverrides(values); err != nil {
				writeFailure(w, http.StatusInternalServerError, err)
				return
			}
			setProxySystemEnvironmentCache(values)
			writeSettings(w)
		default:
			w.Header().Set("Allow", "GET, PUT")
			writeFailure(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
		}
	}
}

func isProxySystemEnvironmentValue(value string) bool {
	if value == "" {
		return true
	}
	for _, char := range value {
		if (char < 'A' || char > 'Z') && (char < 'a' || char > 'z') && (char < '0' || char > '9') {
			return false
		}
	}
	return true
}
