package main

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"connect/connectsvc"
	webp "github.com/SeriousBug/webp-go-pure/std"
)

const integrationImageCompressionSettingsKey = "image_compression"

type imageCompressionQualityConfig struct {
	Enabled bool `json:"enabled"`
	Quality int  `json:"quality"`
}

type imageCompressionPNGConfig struct {
	Enabled bool `json:"enabled"`
	Colors  int  `json:"colors"`
}

type imageCompressionSettings struct {
	JPEG imageCompressionQualityConfig `json:"jpeg"`
	PNG  imageCompressionPNGConfig     `json:"png"`
	WebP imageCompressionQualityConfig `json:"webp"`
}

type imageCompressionResponse struct {
	Status         int    `json:"status"`
	Content        string `json:"content,omitempty"`
	Path           string `json:"path,omitempty"`
	OriginalPath   string `json:"originalPath,omitempty"`
	CompressedPath string `json:"compressedPath,omitempty"`
	Compressed     bool   `json:"compressed"`
}

type imageCompressionQualityUpdate struct {
	Enabled *bool `json:"enabled"`
	Quality *int  `json:"quality"`
}

type imageCompressionPNGUpdate struct {
	Enabled *bool `json:"enabled"`
	Colors  *int  `json:"colors"`
}

type imageCompressionSettingsUpdate struct {
	JPEG imageCompressionQualityUpdate `json:"jpeg"`
	PNG  imageCompressionPNGUpdate     `json:"png"`
	WebP imageCompressionQualityUpdate `json:"webp"`
}

type imageCompressionRequest struct {
	AgentID string `json:"agentId"`
	Path    string `json:"path"`
}

func defaultImageCompressionSettings() imageCompressionSettings {
	return imageCompressionSettings{
		JPEG: imageCompressionQualityConfig{Quality: 75},
		PNG:  imageCompressionPNGConfig{Colors: 128},
		WebP: imageCompressionQualityConfig{Quality: 75},
	}
}

func normalizeImageCompressionSettings(settings imageCompressionSettings) (imageCompressionSettings, error) {
	if settings.JPEG.Quality < 1 || settings.JPEG.Quality > 100 {
		return imageCompressionSettings{}, fmt.Errorf("JPEG 画质必须为 1–100")
	}
	if settings.WebP.Quality < 1 || settings.WebP.Quality > 100 {
		return imageCompressionSettings{}, fmt.Errorf("WebP 画质必须为 1–100")
	}
	switch settings.PNG.Colors {
	case 32, 64, 128, 256:
	default:
		return imageCompressionSettings{}, fmt.Errorf("PNG 颜色数必须为 32、64、128 或 256")
	}
	return settings, nil
}

func mergeImageCompressionSettings(current imageCompressionSettings, update imageCompressionSettingsUpdate) (imageCompressionSettings, error) {
	if update.JPEG.Enabled != nil {
		current.JPEG.Enabled = *update.JPEG.Enabled
	}
	if current.JPEG.Enabled && update.JPEG.Quality != nil {
		current.JPEG.Quality = *update.JPEG.Quality
	}
	if update.PNG.Enabled != nil {
		current.PNG.Enabled = *update.PNG.Enabled
	}
	if current.PNG.Enabled && update.PNG.Colors != nil {
		current.PNG.Colors = *update.PNG.Colors
	}
	if update.WebP.Enabled != nil {
		current.WebP.Enabled = *update.WebP.Enabled
	}
	if current.WebP.Enabled && update.WebP.Quality != nil {
		current.WebP.Quality = *update.WebP.Quality
	}
	return normalizeImageCompressionSettings(current)
}

func readImageCompressionSettings() (imageCompressionSettings, error) {
	settings := defaultImageCompressionSettings()
	db, err := integrationPersistentHostDBOpenFn()
	if err != nil {
		return settings, fmt.Errorf("open integration settings: %w", err)
	}
	if err := ensureIntegrationPersistentSettingsTable(db); err != nil {
		return settings, fmt.Errorf("initialize integration settings: %w", err)
	}
	var raw string
	err = db.QueryRow(`SELECT value FROM `+integrationPersistentSettingsTable+` WHERE key = ?`, integrationImageCompressionSettingsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return settings, fmt.Errorf("read image compression settings: %w", err)
	}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return defaultImageCompressionSettings(), fmt.Errorf("decode image compression settings: %w", err)
	}
	return normalizeImageCompressionSettings(settings)
}

func writeImageCompressionSettings(settings imageCompressionSettings) error {
	normalized, err := normalizeImageCompressionSettings(settings)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return fmt.Errorf("encode image compression settings: %w", err)
	}
	db, err := integrationPersistentHostDBOpenFn()
	if err != nil {
		return fmt.Errorf("open integration settings: %w", err)
	}
	if err := ensureIntegrationPersistentSettingsTable(db); err != nil {
		return fmt.Errorf("initialize integration settings: %w", err)
	}
	if _, err := db.Exec(`INSERT INTO `+integrationPersistentSettingsTable+`(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, integrationImageCompressionSettingsKey, string(encoded)); err != nil {
		return fmt.Errorf("save image compression settings: %w", err)
	}
	return nil
}

func handleImageCompressionSettings() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			settings, err := readImageCompressionSettings()
			if err != nil {
				writeImageCompressionResponse(w, http.StatusInternalServerError, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "settings": settings})
		case http.MethodPost:
			defer r.Body.Close()
			var update imageCompressionSettingsUpdate
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&update); err != nil {
				writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "读取图片压缩配置失败：" + err.Error()})
				return
			}
			settings, err := readImageCompressionSettings()
			if err != nil {
				writeImageCompressionResponse(w, http.StatusInternalServerError, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			settings, err = mergeImageCompressionSettings(settings, update)
			if err != nil {
				writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: err.Error()})
				return
			}
			if err := writeImageCompressionSettings(settings); err != nil {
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

func handleImageCompression(cfg *Config) http.HandlerFunc {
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
			writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "读取图片路径失败：" + err.Error()})
			return
		}
		request.Path = strings.TrimSpace(request.Path)
		if request.Path == "" {
			writeImageCompressionResponse(w, http.StatusBadRequest, imageCompressionResponse{Status: 1, Content: "图片路径不能为空"})
			return
		}
		response := compressInputImagePath(cfg, request.AgentID, request.Path)
		_ = json.NewEncoder(w).Encode(response)
	}
}

func writeImageCompressionResponse(w http.ResponseWriter, status int, response imageCompressionResponse) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}

func normalizeLocalImagePath(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" {
		if strings.EqualFold(parsed.Scheme, "file") {
			value = parsed.Path
			if runtime.GOOS == "windows" && len(value) >= 3 && value[0] == '/' && value[2] == ':' {
				value = value[1:]
			}
			if runtime.GOOS == "windows" && parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
				value = `\\` + parsed.Host + filepath.FromSlash(value)
			}
		} else if !(len(parsed.Scheme) == 1 && len(value) > 2 && value[1] == ':' && (value[2] == '/' || value[2] == '\\')) {
			return "", false
		}
	}
	if strings.HasPrefix(value, "~/") || value == "~" {
		currentUser, err := user.Current()
		if err != nil || strings.TrimSpace(currentUser.HomeDir) == "" {
			return "", false
		}
		value = filepath.Join(currentUser.HomeDir, strings.TrimPrefix(value, "~/"))
	}
	absolute, err := filepath.Abs(filepath.FromSlash(value))
	if err != nil {
		return "", false
	}
	return filepath.Clean(absolute), true
}

func resolveLocalCompressionInputPath(cfg *Config, agentID, raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" {
		if !strings.EqualFold(parsed.Scheme, "file") && !(len(parsed.Scheme) == 1 && len(value) > 2 && value[1] == ':' && (value[2] == '/' || value[2] == '\\')) {
			return "", false
		}
		return normalizeLocalImagePath(value)
	}
	if filepath.IsAbs(filepath.FromSlash(value)) || strings.HasPrefix(value, "~/") || value == "~" {
		return normalizeLocalImagePath(value)
	}
	workspace, err := getWorkspaceByAgentID(cfg, agentID)
	if err != nil {
		return "", false
	}
	absolute, err := filepath.Abs(filepath.Join(workspace, filepath.FromSlash(value)))
	if err != nil || !ensurePathWithinRoot(workspace, absolute) {
		return "", false
	}
	return filepath.Clean(absolute), true
}

func imageCompressionForFormat(settings imageCompressionSettings, format string) (bool, int) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "jpeg", "jpg":
		return settings.JPEG.Enabled, settings.JPEG.Quality
	case "png":
		return settings.PNG.Enabled, settings.PNG.Colors
	case "webp":
		return settings.WebP.Enabled, settings.WebP.Quality
	default:
		return false, 0
	}
}

func compressInputImagePath(cfg *Config, agentID, rawPath string) imageCompressionResponse {
	response := imageCompressionResponse{Status: 0, Path: rawPath, OriginalPath: rawPath}
	sourcePath, ok := resolveLocalCompressionInputPath(cfg, agentID, rawPath)
	if !ok {
		return response
	}
	settings, err := readImageCompressionSettings()
	if err != nil {
		log.Printf("[image-compression] failed original_path=%q compressed_path=%q before_size=0 after_size=0 error=%q", sourcePath, "", err.Error())
		return response
	}
	if !settings.JPEG.Enabled && !settings.PNG.Enabled && !settings.WebP.Enabled {
		return response
	}
	beforeInfo, statErr := os.Stat(sourcePath)
	if statErr != nil || !beforeInfo.Mode().IsRegular() {
		if statErr != nil {
			log.Printf("[image-compression] failed original_path=%q compressed_path=%q before_size=0 after_size=0 error=%q", sourcePath, "", statErr.Error())
		}
		return response
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		log.Printf("[image-compression] failed original_path=%q compressed_path=%q before_size=%d after_size=0 error=%q", sourcePath, "", beforeInfo.Size(), err.Error())
		return response
	}
	expectedFormat := imageCompressionFormatFromPath(sourcePath)
	expectedEnabled, _ := imageCompressionForFormat(settings, expectedFormat)
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		if expectedEnabled {
			return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), 0)
		}
		return response
	}
	enabled, parameter := imageCompressionForFormat(settings, format)
	if !enabled {
		return response
	}
	response.CompressedPath = ""
	if cfg == nil {
		return logImageCompressionFailure(response, sourcePath, "configuration is not initialized", beforeInfo.Size(), 0)
	}
	workspace, err := getWorkspaceByAgentID(cfg, agentID)
	if err != nil {
		return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), 0)
	}
	outputDir := filepath.Join(workspace, "tmp")
	if err := os.MkdirAll(outputDir, 0o755); err != nil || !ensureWritablePathWithinRoot(workspace, outputDir) {
		if err == nil {
			err = errors.New("compression output directory escaped the Agent workspace")
		}
		return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), 0)
	}
	outputPath, err := uniqueImageCompressionPath(outputDir, format)
	if err != nil {
		return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), 0)
	}
	response.CompressedPath = outputPath
	if !ensureWritablePathWithinRoot(workspace, outputPath) {
		return logImageCompressionFailure(response, sourcePath, "compression output path escaped the Agent workspace", beforeInfo.Size(), 0)
	}
	var encoded bytes.Buffer
	switch strings.ToLower(format) {
	case "jpeg":
		err = jpeg.Encode(&encoded, decoded, &jpeg.Options{Quality: parameter})
	case "png":
		var paletted *image.Paletted
		paletted, err = quantizePNG(decoded, parameter)
		if err == nil {
			err = png.Encode(&encoded, paletted)
		}
	case "webp":
		err = webp.Encode(&encoded, decoded, &webp.Options{Quality: parameter, Effort: 3})
	default:
		return response
	}
	if err != nil {
		return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), int64(encoded.Len()))
	}
	file, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), int64(encoded.Len()))
	}
	_, writeErr := io.Copy(file, &encoded)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(outputPath)
		if writeErr == nil {
			writeErr = closeErr
		}
		return logImageCompressionFailure(response, sourcePath, writeErr.Error(), beforeInfo.Size(), int64(encoded.Len()))
	}
	afterInfo, err := os.Stat(outputPath)
	if err != nil {
		_ = os.Remove(outputPath)
		return logImageCompressionFailure(response, sourcePath, err.Error(), beforeInfo.Size(), int64(encoded.Len()))
	}
	if afterInfo.Size() >= beforeInfo.Size() {
		_ = os.Remove(outputPath)
		log.Printf("[image-compression] skipped original_path=%q compressed_path=%q before_size=%d after_size=%d reason=%q", sourcePath, outputPath, beforeInfo.Size(), afterInfo.Size(), "compressed output is not smaller")
		response.CompressedPath = ""
		return response
	}
	response.Path = outputPath
	response.Compressed = true
	log.Printf("[image-compression] completed original_path=%q compressed_path=%q before_size=%d after_size=%d", sourcePath, outputPath, beforeInfo.Size(), afterInfo.Size())
	return response
}

func compressConnectRequestArtifacts(cfg *Config, agentID string, requests []connectsvc.Request) []connectsvc.Request {
	processed := append([]connectsvc.Request(nil), requests...)
	mediaPathRewrites := make([]map[string]string, len(processed))
	compressionResults := make(map[string]imageCompressionResponse)
	for requestIndex := range processed {
		artifacts := strings.Split(processed[requestIndex].Artifacts, ",")
		for artifactIndex, rawPath := range artifacts {
			path := strings.TrimSpace(rawPath)
			kind := compressionMediaKindForPath(path)
			if kind == "" {
				continue
			}
			compressionKey := path
			if resolvedPath, ok := resolveLocalCompressionInputPath(cfg, agentID, path); ok {
				compressionKey = resolvedPath
			}
			result, attempted := compressionResults[compressionKey]
			if !attempted {
				result = compressInputConnectArtifact(cfg, agentID, path, kind)
				compressionResults[compressionKey] = result
			}
			finalPath := result.Path
			if strings.TrimSpace(finalPath) == "" {
				finalPath = path
			}
			artifacts[artifactIndex] = finalPath
			if mediaPathRewrites[requestIndex] == nil {
				mediaPathRewrites[requestIndex] = make(map[string]string)
			}
			mediaPathRewrites[requestIndex][path] = finalPath
		}
		processed[requestIndex].Artifacts = strings.Join(artifacts, ",")
	}
	for requestIndex := range processed {
		requestPathRewrites := mediaPathRewrites[requestIndex]
		if len(requestPathRewrites) == 0 {
			continue
		}
		processed[requestIndex].Request = replaceConnectMediaPaths(cfg, agentID, processed[requestIndex].Request, requestPathRewrites)
		processed[requestIndex].Content = replaceConnectMediaPaths(cfg, agentID, processed[requestIndex].Content, requestPathRewrites)
	}
	return processed
}

func compressInputConnectArtifact(cfg *Config, agentID, path, kind string) imageCompressionResponse {
	switch kind {
	case "image":
		return compressInputImagePath(cfg, agentID, path)
	case "video":
		return compressInputVideoPath(context.Background(), cfg, agentID, path)
	case "audio":
		return compressInputAudioPath(context.Background(), cfg, agentID, path)
	default:
		return imageCompressionResponse{Status: 0, Path: path, OriginalPath: path}
	}
}

func replaceConnectMediaPaths(cfg *Config, agentID, content string, mediaPathRewrites map[string]string) string {
	if content == "" || len(mediaPathRewrites) == 0 {
		return content
	}
	pathAliases := make(map[string]string, len(mediaPathRewrites)*5)
	ambiguousAliases := make(map[string]struct{})
	addAlias := func(alias, compressedPath string) {
		if alias == "" {
			return
		}
		if _, ambiguous := ambiguousAliases[alias]; ambiguous {
			return
		}
		if existing, ok := pathAliases[alias]; ok && existing != compressedPath {
			delete(pathAliases, alias)
			ambiguousAliases[alias] = struct{}{}
			return
		}
		pathAliases[alias] = compressedPath
	}
	workspace, _ := getWorkspaceByAgentID(cfg, agentID)
	for originalPath, finalPath := range mediaPathRewrites {
		addAlias(originalPath, finalPath)
		absolutePath, ok := resolveLocalCompressionInputPath(cfg, agentID, originalPath)
		if !ok {
			continue
		}
		addAlias(absolutePath, finalPath)
		for _, suffix := range mediaPathSuffixAliases(absolutePath) {
			addAlias(suffix, finalPath)
			addAlias("./"+suffix, finalPath)
		}
		if workspace == "" {
			continue
		}
		relativePath, err := filepath.Rel(workspace, absolutePath)
		if err != nil || relativePath == "." || filepath.IsAbs(relativePath) || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
			continue
		}
		relativePath = filepath.ToSlash(relativePath)
		addAlias(relativePath, finalPath)
		addAlias("./"+relativePath, finalPath)
	}
	paths := make([]string, 0, len(pathAliases))
	for path := range pathAliases {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(i, j int) bool { return len(paths[i]) > len(paths[j]) })
	var builder strings.Builder
	cursor := 0
	for cursor < len(content) {
		bestStart, bestEnd, bestReplacement := -1, -1, ""
		for _, originalPath := range paths {
			searchAt := cursor
			for searchAt < len(content) {
				offset := strings.Index(content[searchAt:], originalPath)
				if offset < 0 {
					break
				}
				start := searchAt + offset
				end := start + len(originalPath)
				if isMediaPathBoundary(content, start, true) && isMediaPathBoundary(content, end, false) {
					if bestStart < 0 || start < bestStart || (start == bestStart && end > bestEnd) {
						bestStart, bestEnd, bestReplacement = start, end, pathAliases[originalPath]
					}
					break
				}
				searchAt = start + 1
			}
		}
		if bestStart < 0 {
			builder.WriteString(content[cursor:])
			break
		}
		builder.WriteString(content[cursor:bestStart])
		builder.WriteString(bestReplacement)
		cursor = bestEnd
	}
	return builder.String()
}

func mediaPathSuffixAliases(rawPath string) []string {
	cleaned := strings.Trim(filepath.ToSlash(filepath.Clean(rawPath)), "/")
	parts := strings.Split(cleaned, "/")
	if len(parts) < 2 {
		return nil
	}
	aliases := make([]string, 0, len(parts)-1)
	for index := 0; index < len(parts)-1; index++ {
		aliases = append(aliases, strings.Join(parts[index:], "/"))
	}
	return aliases
}

func isMediaPathBoundary(value string, index int, before bool) bool {
	if before {
		if index <= 0 {
			return true
		}
		r, _ := utf8.DecodeLastRuneInString(value[:index])
		return !isMediaPathRune(r)
	}
	if index >= len(value) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(value[index:])
	return !isMediaPathRune(r)
}

func isMediaPathRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(`/\\._-~%`, r)
}

func isSupportedImagePathExtension(rawPath string) bool {
	return imageCompressionFormatFromPath(rawPath) != ""
}

func imageCompressionFormatFromPath(rawPath string) string {
	localPath, ok := normalizeLocalImagePath(rawPath)
	if !ok {
		return ""
	}
	switch strings.ToLower(filepath.Ext(localPath)) {
	case ".jpg", ".jpeg":
		return "jpeg"
	case ".png":
		return "png"
	case ".webp":
		return "webp"
	default:
		return ""
	}
}

func logImageCompressionFailure(response imageCompressionResponse, sourcePath, message string, beforeSize, afterSize int64) imageCompressionResponse {
	log.Printf("[image-compression] failed original_path=%q compressed_path=%q before_size=%d after_size=%d error=%q", sourcePath, response.CompressedPath, beforeSize, afterSize, message)
	response.Path = response.OriginalPath
	response.Compressed = false
	return response
}

func uniqueImageCompressionPath(directory, format string) (string, error) {
	var random [8]byte
	if _, err := cryptorand.Read(random[:]); err != nil {
		return "", err
	}
	filename := "image_compression_" + time.Now().Format("20060102_150405_000000000") + "_" + hex.EncodeToString(random[:]) + "." + strings.ToLower(format)
	return filepath.Join(directory, filename), nil
}

type pngQuantizedColor struct {
	R, G, B, A uint8
	Count      uint64
}

type pngColorBox struct {
	Colors []pngQuantizedColor
	Count  uint64
}

func quantizePNG(source image.Image, maxColors int) (*image.Paletted, error) {
	if maxColors != 32 && maxColors != 64 && maxColors != 128 && maxColors != 256 {
		return nil, fmt.Errorf("unsupported PNG palette size %d", maxColors)
	}
	const redLevels = 32
	const greenLevels = 32
	const blueLevels = 32
	const alphaLevels = 16
	bucketCount := redLevels * greenLevels * blueLevels * alphaLevels
	counts := make([]uint64, bucketCount)
	redSums := make([]uint64, bucketCount)
	greenSums := make([]uint64, bucketCount)
	blueSums := make([]uint64, bucketCount)
	alphaSums := make([]uint64, bucketCount)
	bounds := source.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			value := color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA)
			r8, g8, b8, a8 := value.R, value.G, value.B, value.A
			index := (((int(a8>>4)*redLevels+int(r8>>3))*greenLevels+int(g8>>3))*blueLevels + int(b8>>3))
			counts[index]++
			redSums[index] += uint64(r8)
			greenSums[index] += uint64(g8)
			blueSums[index] += uint64(b8)
			alphaSums[index] += uint64(a8)
		}
	}
	colors := make([]pngQuantizedColor, 0, bucketCount)
	for index, count := range counts {
		if count == 0 {
			continue
		}
		colors = append(colors, pngQuantizedColor{
			R:     uint8((redSums[index] + count/2) / count),
			G:     uint8((greenSums[index] + count/2) / count),
			B:     uint8((blueSums[index] + count/2) / count),
			A:     uint8((alphaSums[index] + count/2) / count),
			Count: count,
		})
	}
	if len(colors) == 0 {
		return nil, errors.New("PNG image is empty")
	}
	boxes := []pngColorBox{{Colors: colors, Count: uint64(bounds.Dx()) * uint64(bounds.Dy())}}
	for len(boxes) < maxColors {
		splitIndex := -1
		for i := range boxes {
			if len(boxes[i].Colors) < 2 || (splitIndex >= 0 && len(boxes[i].Colors) <= len(boxes[splitIndex].Colors)) {
				continue
			}
			splitIndex = i
		}
		if splitIndex < 0 {
			break
		}
		left, right, ok := splitPNGColorBox(boxes[splitIndex])
		if !ok {
			break
		}
		boxes[splitIndex] = left
		boxes = append(boxes, right)
	}
	palette := make(color.Palette, 0, len(boxes))
	for _, box := range boxes {
		var r, g, b, a, count uint64
		for _, item := range box.Colors {
			weight := item.Count
			r += uint64(item.R) * weight
			g += uint64(item.G) * weight
			b += uint64(item.B) * weight
			a += uint64(item.A) * weight
			count += weight
		}
		palette = append(palette, color.NRGBA{
			R: uint8((r + count/2) / count), G: uint8((g + count/2) / count),
			B: uint8((b + count/2) / count), A: uint8((a + count/2) / count),
		})
	}
	paletteColors := make([]pngQuantizedColor, len(palette))
	for i, entry := range palette {
		value := color.NRGBAModel.Convert(entry).(color.NRGBA)
		paletteColors[i] = pngQuantizedColor{R: value.R, G: value.G, B: value.B, A: value.A}
	}
	root := buildPNGPaletteTree(paletteColors, nil)
	destination := image.NewPaletted(bounds, palette)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			value := color.NRGBAModel.Convert(source.At(x, y)).(color.NRGBA)
			best := pngPaletteMatch{Index: 0, Distance: int(^uint(0) >> 1)}
			nearestPNGPaletteColor(root, paletteColors, value, &best)
			destination.SetColorIndex(x, y, uint8(best.Index))
		}
	}
	return destination, nil
}

func splitPNGColorBox(box pngColorBox) (pngColorBox, pngColorBox, bool) {
	minValues := [4]uint8{255, 255, 255, 255}
	maxValues := [4]uint8{}
	for _, item := range box.Colors {
		values := [4]uint8{item.R, item.G, item.B, item.A}
		for channel, value := range values {
			if value < minValues[channel] {
				minValues[channel] = value
			}
			if value > maxValues[channel] {
				maxValues[channel] = value
			}
		}
	}
	channel := 0
	for candidate := 1; candidate < 4; candidate++ {
		if int(maxValues[candidate]-minValues[candidate]) > int(maxValues[channel]-minValues[channel]) {
			channel = candidate
		}
	}
	if maxValues[channel] == minValues[channel] {
		return pngColorBox{}, pngColorBox{}, false
	}
	channelValue := func(item pngQuantizedColor) uint8 {
		switch channel {
		case 0:
			return item.R
		case 1:
			return item.G
		case 2:
			return item.B
		default:
			return item.A
		}
	}
	sort.Slice(box.Colors, func(i, j int) bool { return channelValue(box.Colors[i]) < channelValue(box.Colors[j]) })
	var cumulative uint64
	splitAt := len(box.Colors) / 2
	for i, item := range box.Colors {
		cumulative += item.Count
		if cumulative*2 >= box.Count {
			splitAt = i + 1
			break
		}
	}
	if splitAt <= 0 || splitAt >= len(box.Colors) {
		splitAt = len(box.Colors) / 2
	}
	leftColors := append([]pngQuantizedColor(nil), box.Colors[:splitAt]...)
	rightColors := append([]pngQuantizedColor(nil), box.Colors[splitAt:]...)
	var leftCount, rightCount uint64
	for _, item := range leftColors {
		leftCount += item.Count
	}
	for _, item := range rightColors {
		rightCount += item.Count
	}
	return pngColorBox{Colors: leftColors, Count: leftCount}, pngColorBox{Colors: rightColors, Count: rightCount}, true
}

type pngPaletteNode struct {
	ColorIndex int
	Axis       int
	Left       *pngPaletteNode
	Right      *pngPaletteNode
}

type pngPaletteMatch struct {
	Index    int
	Distance int
}

func buildPNGPaletteTree(colors []pngQuantizedColor, indexes []int) *pngPaletteNode {
	if indexes == nil {
		indexes = make([]int, 0, len(colors))
		for index := range colors {
			indexes = append(indexes, index)
		}
	}
	return buildPNGPaletteTreeFromIndexes(colors, indexes)
}

func buildPNGPaletteTreeFromIndexes(colors []pngQuantizedColor, indexes []int) *pngPaletteNode {
	if len(indexes) == 0 {
		return nil
	}
	minValues := [4]uint8{255, 255, 255, 255}
	maxValues := [4]uint8{}
	for _, index := range indexes {
		values := [4]uint8{colors[index].R, colors[index].G, colors[index].B, colors[index].A}
		for channel, value := range values {
			if value < minValues[channel] {
				minValues[channel] = value
			}
			if value > maxValues[channel] {
				maxValues[channel] = value
			}
		}
	}
	axis := 0
	for channel := 1; channel < 4; channel++ {
		if maxValues[channel]-minValues[channel] > maxValues[axis]-minValues[axis] {
			axis = channel
		}
	}
	channelValue := func(index int) uint8 {
		value := colors[index]
		switch axis {
		case 0:
			return value.R
		case 1:
			return value.G
		case 2:
			return value.B
		default:
			return value.A
		}
	}
	sort.Slice(indexes, func(i, j int) bool { return channelValue(indexes[i]) < channelValue(indexes[j]) })
	middle := len(indexes) / 2
	return &pngPaletteNode{
		ColorIndex: indexes[middle], Axis: axis,
		Left:  buildPNGPaletteTreeFromIndexes(colors, indexes[:middle]),
		Right: buildPNGPaletteTreeFromIndexes(colors, indexes[middle+1:]),
	}
}

func nearestPNGPaletteColor(node *pngPaletteNode, palette []pngQuantizedColor, value color.NRGBA, best *pngPaletteMatch) {
	if node == nil {
		return
	}
	entry := palette[node.ColorIndex]
	dr, dg, db, da := int(value.R)-int(entry.R), int(value.G)-int(entry.G), int(value.B)-int(entry.B), int(value.A)-int(entry.A)
	distance := dr*dr + dg*dg + db*db + da*da
	if distance < best.Distance {
		best.Index = node.ColorIndex
		best.Distance = distance
	}
	valueAxis, paletteAxis := int(value.R), int(entry.R)
	switch node.Axis {
	case 1:
		valueAxis, paletteAxis = int(value.G), int(entry.G)
	case 2:
		valueAxis, paletteAxis = int(value.B), int(entry.B)
	case 3:
		valueAxis, paletteAxis = int(value.A), int(entry.A)
	}
	near, far := node.Left, node.Right
	delta := valueAxis - paletteAxis
	if delta > 0 {
		near, far = node.Right, node.Left
	}
	nearestPNGPaletteColor(near, palette, value, best)
	if delta*delta <= best.Distance {
		nearestPNGPaletteColor(far, palette, value, best)
	}
}
