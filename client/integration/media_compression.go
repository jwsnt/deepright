package main

import (
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	integrationVideoCompressionSettingsKey = "video_compression"
	integrationAudioCompressionSettingsKey = "audio_compression"
	mediaCompressionTimeout                = 2 * time.Hour
)

type videoCompressionSettings struct {
	Enabled bool `json:"enabled"`
	Quality int  `json:"quality"`
}

type videoCompressionSettingsUpdate struct {
	Enabled *bool `json:"enabled"`
	Quality *int  `json:"quality"`
}

type audioCompressionSettings struct {
	Enabled     bool `json:"enabled"`
	BitrateKbps int  `json:"bitrateKbps"`
}

type audioCompressionSettingsUpdate struct {
	Enabled     *bool `json:"enabled"`
	BitrateKbps *int  `json:"bitrateKbps"`
}

func defaultVideoCompressionSettings() videoCompressionSettings {
	return videoCompressionSettings{Quality: 75}
}

func defaultAudioCompressionSettings() audioCompressionSettings {
	return audioCompressionSettings{BitrateKbps: 96}
}

func normalizeVideoCompressionSettings(settings videoCompressionSettings) (videoCompressionSettings, error) {
	if settings.Quality < 1 || settings.Quality > 100 {
		return videoCompressionSettings{}, fmt.Errorf("视频画质必须为 1–100")
	}
	return settings, nil
}

func normalizeAudioCompressionSettings(settings audioCompressionSettings) (audioCompressionSettings, error) {
	switch settings.BitrateKbps {
	case 32, 48, 64, 96, 128, 192:
	default:
		return audioCompressionSettings{}, fmt.Errorf("音频码率必须为 32、48、64、96、128 或 192 kbps")
	}
	return settings, nil
}

func readIntegrationPersistentSetting(key string, value interface{}) (bool, error) {
	db, err := integrationPersistentHostDBOpenFn()
	if err != nil {
		return false, fmt.Errorf("open integration settings: %w", err)
	}
	if err := ensureIntegrationPersistentSettingsTable(db); err != nil {
		return false, fmt.Errorf("initialize integration settings: %w", err)
	}
	var raw string
	err = db.QueryRow(`SELECT value FROM `+integrationPersistentSettingsTable+` WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read integration setting %q: %w", key, err)
	}
	if err := json.Unmarshal([]byte(raw), value); err != nil {
		return false, fmt.Errorf("decode integration setting %q: %w", key, err)
	}
	return true, nil
}

func writeIntegrationPersistentSetting(key string, value interface{}) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode integration setting %q: %w", key, err)
	}
	db, err := integrationPersistentHostDBOpenFn()
	if err != nil {
		return fmt.Errorf("open integration settings: %w", err)
	}
	if err := ensureIntegrationPersistentSettingsTable(db); err != nil {
		return fmt.Errorf("initialize integration settings: %w", err)
	}
	if _, err := db.Exec(`INSERT INTO `+integrationPersistentSettingsTable+`(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(encoded)); err != nil {
		return fmt.Errorf("save integration setting %q: %w", key, err)
	}
	return nil
}

func readVideoCompressionSettings() (videoCompressionSettings, error) {
	settings := defaultVideoCompressionSettings()
	if _, err := readIntegrationPersistentSetting(integrationVideoCompressionSettingsKey, &settings); err != nil {
		return defaultVideoCompressionSettings(), err
	}
	return normalizeVideoCompressionSettings(settings)
}

func writeVideoCompressionSettings(settings videoCompressionSettings) error {
	normalized, err := normalizeVideoCompressionSettings(settings)
	if err != nil {
		return err
	}
	return writeIntegrationPersistentSetting(integrationVideoCompressionSettingsKey, normalized)
}

func readAudioCompressionSettings() (audioCompressionSettings, error) {
	settings := defaultAudioCompressionSettings()
	if _, err := readIntegrationPersistentSetting(integrationAudioCompressionSettingsKey, &settings); err != nil {
		return defaultAudioCompressionSettings(), err
	}
	return normalizeAudioCompressionSettings(settings)
}

func writeAudioCompressionSettings(settings audioCompressionSettings) error {
	normalized, err := normalizeAudioCompressionSettings(settings)
	if err != nil {
		return err
	}
	return writeIntegrationPersistentSetting(integrationAudioCompressionSettingsKey, normalized)
}

func handleVideoCompressionSettings() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			settings, err := readVideoCompressionSettings()
			if err != nil {
				writeImageCompressionResponse(w, http.StatusInternalServerError, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "settings": settings})
		case http.MethodPost:
			defer r.Body.Close()
			var update videoCompressionSettingsUpdate
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&update); err != nil {
				writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "读取视频压缩配置失败：" + err.Error()})
				return
			}
			settings, err := readVideoCompressionSettings()
			if err != nil {
				writeImageCompressionResponse(w, http.StatusInternalServerError, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			if update.Enabled != nil {
				settings.Enabled = *update.Enabled
			}
			if settings.Enabled && update.Quality != nil {
				settings.Quality = *update.Quality
			}
			if err := writeVideoCompressionSettings(settings); err != nil {
				writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "settings": settings})
		default:
			w.Header().Set("Allow", "GET, POST")
			writeImageCompressionResponse(w, http.StatusMethodNotAllowed, imageCompressionResponse{Status: 1, Content: "Method not allowed"})
		}
	}
}

func handleAudioCompressionSettings() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			settings, err := readAudioCompressionSettings()
			if err != nil {
				writeImageCompressionResponse(w, http.StatusInternalServerError, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "settings": settings})
		case http.MethodPost:
			defer r.Body.Close()
			var update audioCompressionSettingsUpdate
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&update); err != nil {
				writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "读取音频压缩配置失败：" + err.Error()})
				return
			}
			settings, err := readAudioCompressionSettings()
			if err != nil {
				writeImageCompressionResponse(w, http.StatusInternalServerError, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			if update.Enabled != nil {
				settings.Enabled = *update.Enabled
			}
			if settings.Enabled && update.BitrateKbps != nil {
				settings.BitrateKbps = *update.BitrateKbps
			}
			if err := writeAudioCompressionSettings(settings); err != nil {
				writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "settings": settings})
		default:
			w.Header().Set("Allow", "GET, POST")
			writeImageCompressionResponse(w, http.StatusMethodNotAllowed, imageCompressionResponse{Status: 1, Content: "Method not allowed"})
		}
	}
}

func handleVideoCompression(cfg *Config) http.HandlerFunc {
	return handleCompressionRequest(cfg, "video")
}

func handleAudioCompression(cfg *Config) http.HandlerFunc {
	return handleCompressionRequest(cfg, "audio")
}

func handleCompressionRequest(cfg *Config, kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeImageCompressionResponse(w, http.StatusMethodNotAllowed, imageCompressionResponse{Status: 1, Content: "Method not allowed"})
			return
		}
		defer r.Body.Close()
		var request imageCompressionRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "读取媒体路径失败：" + err.Error()})
			return
		}
		request.Path = strings.TrimSpace(request.Path)
		if request.Path == "" {
			writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "媒体路径不能为空"})
			return
		}
		var response imageCompressionResponse
		switch kind {
		case "video":
			response = compressInputVideoPath(r.Context(), cfg, request.AgentID, request.Path)
		case "audio":
			response = compressInputAudioPath(r.Context(), cfg, request.AgentID, request.Path)
		default:
			response = imageCompressionResponse{Status: http.StatusBadRequest, Content: "Unsupported media compression type"}
			writeImageCompressionResponse(w, http.StatusBadRequest, response)
			return
		}
		_ = json.NewEncoder(w).Encode(response)
	}
}

func compressionMediaKindForPath(rawPath string) string {
	localPath, ok := normalizeLocalImagePath(rawPath)
	if !ok {
		return ""
	}
	switch strings.ToLower(filepath.Ext(localPath)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return "image"
	case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi", ".mpeg", ".mpg", ".wmv", ".flv", ".3gp", ".3g2", ".ts", ".m2ts", ".mts", ".ogv", ".vob":
		return "video"
	case ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg", ".oga", ".opus", ".wma", ".aiff", ".aif", ".amr":
		return "audio"
	default:
		return ""
	}
}

func bundledCompressionFFmpegPath() (string, error) {
	executable, err := integrationExecutableFn()
	if err != nil {
		return "", fmt.Errorf("resolve Integration executable: %w", err)
	}
	executableDir := filepath.Dir(executable)
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	platformDir := runtime.GOOS + "-" + runtime.GOARCH
	candidates := []string{
		filepath.Join(executableDir, "ffmpeg", platformDir, name),
		filepath.Join(executableDir, "..", "Resources", "ffmpeg", platformDir, name),
	}
	for _, candidate := range candidates {
		info, statErr := os.Stat(candidate)
		if statErr == nil && info.Mode().IsRegular() {
			absolute, err := filepath.Abs(candidate)
			if err != nil {
				return "", fmt.Errorf("resolve bundled FFmpeg absolute path: %w", err)
			}
			return absolute, nil
		}
	}
	return "", fmt.Errorf("包内 FFmpeg 不存在（查找目录：%s/ffmpeg）", executableDir)
}

func videoCompressionCRF(quality int) int {
	quality = max(1, min(100, quality))
	return 18 + ((100-quality)*20+49)/99
}

func uniqueMediaCompressionPath(directory, prefix, extension string) (string, error) {
	var random [8]byte
	if _, err := cryptorand.Read(random[:]); err != nil {
		return "", err
	}
	filename := prefix + time.Now().Format("20060102_150405_000000000") + "_" + hex.EncodeToString(random[:]) + "." + strings.ToLower(extension)
	return filepath.Join(directory, filename), nil
}

func mediaCompressionOutputPath(cfg *Config, agentID, prefix, extension string) (string, string, error) {
	workspace, err := getWorkspaceByAgentID(cfg, agentID)
	if err != nil {
		return "", "", err
	}
	outputDir := filepath.Join(workspace, "tmp")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", "", err
	}
	if !ensureWritablePathWithinRoot(workspace, outputDir) {
		return "", "", errors.New("compression output directory escaped the Agent workspace")
	}
	outputPath, err := uniqueMediaCompressionPath(outputDir, prefix, extension)
	if err != nil {
		return "", "", err
	}
	if !ensureWritablePathWithinRoot(workspace, outputPath) {
		return "", "", errors.New("compression output path escaped the Agent workspace")
	}
	return workspace, outputPath, nil
}

func compressInputVideoPath(parent context.Context, cfg *Config, agentID, rawPath string) imageCompressionResponse {
	return compressFFmpegInput(parent, cfg, agentID, rawPath, "video")
}

func compressInputAudioPath(parent context.Context, cfg *Config, agentID, rawPath string) imageCompressionResponse {
	return compressFFmpegInput(parent, cfg, agentID, rawPath, "audio")
}

func compressFFmpegInput(parent context.Context, cfg *Config, agentID, rawPath, kind string) imageCompressionResponse {
	response := imageCompressionResponse{Status: 0, Path: rawPath, OriginalPath: rawPath}
	sourcePath, ok := resolveLocalCompressionInputPath(cfg, agentID, rawPath)
	if !ok || compressionMediaKindForPath(sourcePath) != kind {
		return response
	}
	var enabled bool
	var videoSettings videoCompressionSettings
	var audioSettings audioCompressionSettings
	var settingsErr error
	if kind == "video" {
		videoSettings, settingsErr = readVideoCompressionSettings()
		if settingsErr == nil {
			enabled = videoSettings.Enabled
		}
	} else {
		audioSettings, settingsErr = readAudioCompressionSettings()
		if settingsErr == nil {
			enabled = audioSettings.Enabled
		}
	}
	if settingsErr != nil {
		return logMediaCompressionFailure(response, kind, sourcePath, "", 0, 0, settingsErr)
	}
	if !enabled {
		return response
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return logMediaCompressionFailure(response, kind, sourcePath, "", 0, 0, err)
	}
	if !info.Mode().IsRegular() {
		return logMediaCompressionFailure(response, kind, sourcePath, "", info.Size(), 0, errors.New("source path is not a regular file"))
	}
	if parent == nil {
		parent = context.Background()
	}
	ffmpegPath, err := bundledCompressionFFmpegPath()
	if err != nil {
		return logMediaCompressionFailure(response, kind, sourcePath, "", info.Size(), 0, err)
	}
	if cfg == nil {
		return logMediaCompressionFailure(response, kind, sourcePath, "", info.Size(), 0, errors.New("configuration is not initialized"))
	}
	workspace, outputPath, err := mediaCompressionOutputPath(cfg, agentID, kind+"_compression_", map[string]string{"video": "mp4", "audio": "mp3"}[kind])
	if err != nil {
		return logMediaCompressionFailure(response, kind, sourcePath, "", info.Size(), 0, err)
	}
	response.CompressedPath = outputPath
	temporaryFile, err := os.CreateTemp(filepath.Dir(outputPath), "."+filepath.Base(outputPath)+".*.partial")
	if err != nil {
		return logMediaCompressionFailure(response, kind, sourcePath, outputPath, info.Size(), 0, err)
	}
	temporaryPath := temporaryFile.Name()
	if err := temporaryFile.Close(); err != nil {
		_ = os.Remove(temporaryPath)
		return logMediaCompressionFailure(response, kind, sourcePath, outputPath, info.Size(), 0, err)
	}
	if !ensureWritablePathWithinRoot(workspace, temporaryPath) {
		_ = os.Remove(temporaryPath)
		return logMediaCompressionFailure(response, kind, sourcePath, outputPath, info.Size(), 0, errors.New("temporary output path escaped the Agent workspace"))
	}
	commandCtx, cancel := context.WithTimeout(parent, mediaCompressionTimeout)
	defer cancel()
	var args []string
	if kind == "video" {
		args = []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", sourcePath,
			"-map", "0:v:0", "-map", "0:a?", "-map_metadata", "0", "-c:v", "libx264", "-preset", "fast",
			"-crf", strconv.Itoa(videoCompressionCRF(videoSettings.Quality)), "-fps_mode", "passthrough", "-c:a", "copy",
			"-movflags", "+faststart", "-f", "mp4", temporaryPath}
	} else {
		args = []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", sourcePath,
			"-map", "0:a:0", "-map_metadata", "0", "-vn", "-c:a", "libmp3lame", "-b:a",
			strconv.Itoa(audioSettings.BitrateKbps) + "k", "-f", "mp3", temporaryPath}
	}
	command := mediaCompressionCommandContextFn(commandCtx, ffmpegPath, args...)
	commandOutput, commandErr := command.CombinedOutput()
	if commandErr != nil {
		afterSize := fileSizeIfExists(temporaryPath)
		_ = os.Remove(temporaryPath)
		return logMediaCompressionFailure(response, kind, sourcePath, outputPath, info.Size(), afterSize, fmt.Errorf("bundled FFmpeg failed: %w: %s", commandErr, strings.TrimSpace(string(commandOutput))))
	}
	compressedInfo, err := os.Stat(temporaryPath)
	if err != nil {
		_ = os.Remove(temporaryPath)
		return logMediaCompressionFailure(response, kind, sourcePath, outputPath, info.Size(), 0, err)
	}
	if compressedInfo.Size() >= info.Size() {
		_ = os.Remove(temporaryPath)
		log.Printf("[media-compression] skipped kind=%s original_path=%q compressed_path=%q before_size=%d after_size=%d reason=%q", kind, sourcePath, outputPath, info.Size(), compressedInfo.Size(), "compressed output is not smaller")
		response.CompressedPath = ""
		return response
	}
	if err := os.Link(temporaryPath, outputPath); err != nil {
		_ = os.Remove(temporaryPath)
		return logMediaCompressionFailure(response, kind, sourcePath, outputPath, info.Size(), compressedInfo.Size(), fmt.Errorf("publish compressed media without replacing an existing file: %w", err))
	}
	if err := os.Remove(temporaryPath); err != nil {
		log.Printf("[media-compression] remove partial output failed kind=%s path=%q error=%q", kind, temporaryPath, err.Error())
	}
	response.Path = outputPath
	response.Compressed = true
	log.Printf("[media-compression] completed kind=%s original_path=%q compressed_path=%q before_size=%d after_size=%d", kind, sourcePath, outputPath, info.Size(), compressedInfo.Size())
	return response
}

func fileSizeIfExists(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func logMediaCompressionFailure(response imageCompressionResponse, kind, sourcePath, compressedPath string, beforeSize, afterSize int64, err error) imageCompressionResponse {
	if err == nil {
		err = errors.New("unknown media compression failure")
	}
	log.Printf("[media-compression] failed kind=%s original_path=%q compressed_path=%q before_size=%d after_size=%d error=%q", kind, sourcePath, compressedPath, beforeSize, afterSize, err.Error())
	response.Path = response.OriginalPath
	response.Compressed = false
	return response
}

var mediaCompressionCommandContextFn = exec.CommandContext
