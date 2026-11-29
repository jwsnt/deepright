package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	tokenconsume "integration/consume"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const (
	integrationDeepSeekASREndpoint = "https://api.deepseek.com/v1/tools/asr"
	integrationASRMaxBytes         = 8 << 20
	integrationASRMaxErrorBytes    = 8 << 10
	integrationASRTimeout          = 2 * time.Minute
)

const integrationASRAgentHeader = "X-DeepRight-Agent-Id"

type integrationASRResponse struct {
	RequestID  string `json:"request_id,omitempty"`
	Text       string `json:"text,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

func writeIntegrationASRJSON(w http.ResponseWriter, status int, payload map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func integrationASRUpstreamError(status int, body []byte) string {
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil {
		if message := strings.TrimSpace(payload.Error.Message); message != "" {
			return message
		}
		if message := strings.TrimSpace(payload.Message); message != "" {
			return message
		}
	}
	if statusText := strings.TrimSpace(http.StatusText(status)); statusText != "" {
		return statusText
	}
	return "上游语音识别服务返回错误"
}

func integrationASRAudioSupported(contentType string, body []byte) bool {
	contentType = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if contentType == "audio/wav" || contentType == "audio/x-wav" || contentType == "audio/wave" {
		return len(body) >= 44 && string(body[:4]) == "RIFF" && string(body[8:12]) == "WAVE" && integrationASRPCM16WAV(body)
	}
	if contentType == "audio/ogg" || contentType == "application/ogg" {
		return len(body) >= 32 && string(body[:4]) == "OggS" && bytes.Contains(body, []byte("OpusHead"))
	}
	return false
}

func integrationASRPCM16WAV(body []byte) bool {
	if len(body) < 44 || string(body[12:16]) != "fmt " {
		return false
	}
	chunkSize := int(binary.LittleEndian.Uint32(body[16:20]))
	if chunkSize < 16 || 20+chunkSize > len(body) {
		return false
	}
	return binary.LittleEndian.Uint16(body[20:22]) == 1 &&
		binary.LittleEndian.Uint16(body[22:24]) == 1 &&
		binary.LittleEndian.Uint16(body[34:36]) == 16
}

func handleDeepSeekASR(client *http.Client) http.HandlerFunc {
	if client == nil {
		client = http.DefaultClient
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeIntegrationASRJSON(w, http.StatusMethodNotAllowed, map[string]interface{}{"status": 1, "content": "method not allowed"})
			return
		}
		if cronDB == nil {
			writeIntegrationASRJSON(w, http.StatusServiceUnavailable, map[string]interface{}{"status": 1, "content": "db not ready"})
			return
		}
		agentID := strings.TrimSpace(r.Header.Get(integrationASRAgentHeader))
		if agentID == "" {
			writeIntegrationASRJSON(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "缺少当前会话 Agent"})
			return
		}
		token, err := lookupTokenByModel(cronDB, "deepseek")
		if err != nil {
			writeIntegrationASRJSON(w, http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "读取 DeepSeek token 失败"})
			return
		}
		token = strings.TrimSpace(token)
		if token == "" || token == "**********" {
			writeIntegrationASRJSON(w, http.StatusUnauthorized, map[string]interface{}{"status": 1, "content": "未配置 DeepSeek token"})
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, integrationASRMaxBytes+1))
		if err != nil {
			writeIntegrationASRJSON(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "读取音频失败"})
			return
		}
		if len(body) == 0 {
			writeIntegrationASRJSON(w, http.StatusBadRequest, map[string]interface{}{"status": 1, "content": "音频内容不能为空"})
			return
		}
		if len(body) > integrationASRMaxBytes {
			writeIntegrationASRJSON(w, http.StatusRequestEntityTooLarge, map[string]interface{}{"status": 1, "content": "单段音频不能超过 8 MiB"})
			return
		}
		if !integrationASRAudioSupported(r.Header.Get("Content-Type"), body) {
			writeIntegrationASRJSON(w, http.StatusUnsupportedMediaType, map[string]interface{}{"status": 1, "content": "仅支持 16 位单声道 PCM WAV 或 Ogg Opus 音频"})
			return
		}

		var form bytes.Buffer
		writer := multipart.NewWriter(&form)
		filename := "speech.wav"
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "audio/ogg") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/ogg") {
			filename = "speech.ogg"
		}
		part, err := writer.CreateFormFile("file", filename)
		if err == nil {
			_, err = part.Write(body)
		}
		if err == nil {
			err = writer.Close()
		}
		if err != nil {
			writeIntegrationASRJSON(w, http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "封装音频请求失败"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), integrationASRTimeout)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, integrationDeepSeekASREndpoint, bytes.NewReader(form.Bytes()))
		if err != nil {
			writeIntegrationASRJSON(w, http.StatusInternalServerError, map[string]interface{}{"status": 1, "content": "创建语音识别请求失败"})
			return
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		request.Header.Set("Accept", "application/json")
		response, err := client.Do(request)
		if err != nil {
			if ctx.Err() != nil {
				writeIntegrationASRJSON(w, http.StatusGatewayTimeout, map[string]interface{}{"status": 1, "content": "语音识别请求超时或已取消"})
			} else {
				writeIntegrationASRJSON(w, http.StatusBadGateway, map[string]interface{}{"status": 1, "content": "无法连接语音识别服务"})
			}
			return
		}
		defer response.Body.Close()
		responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, integrationASRMaxErrorBytes))
		if readErr != nil {
			writeIntegrationASRJSON(w, http.StatusBadGateway, map[string]interface{}{"status": 1, "content": "读取语音识别响应失败"})
			return
		}
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			message := integrationASRUpstreamError(response.StatusCode, responseBody)
			writeIntegrationASRJSON(w, response.StatusCode, map[string]interface{}{"status": 1, "content": fmt.Sprintf("语音识别失败（%d）：%s", response.StatusCode, message)})
			return
		}
		var result integrationASRResponse
		if err := json.Unmarshal(responseBody, &result); err != nil {
			writeIntegrationASRJSON(w, http.StatusBadGateway, map[string]interface{}{"status": 1, "content": "语音识别响应格式错误"})
			return
		}
		if _, err := tokenconsume.Insert(cronDB, tokenconsume.Record{
			DurationMS: result.DurationMS,
			Model:      "deepseek",
			AgentID:    agentID,
			Function:   "语音识别",
		}); err != nil {
			log.Printf("[asr] record voice usage failed: %v", err)
		}
		writeIntegrationASRJSON(w, http.StatusOK, map[string]interface{}{
			"status":      0,
			"text":        result.Text,
			"request_id":  result.RequestID,
			"duration_ms": result.DurationMS,
		})
	}
}
