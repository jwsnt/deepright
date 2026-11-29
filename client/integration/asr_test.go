package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	tokenconsume "integration/consume"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func integrationTestASRWAV() []byte {
	body := make([]byte, 46)
	copy(body[0:4], "RIFF")
	binary.LittleEndian.PutUint32(body[4:8], 38)
	copy(body[8:12], "WAVE")
	copy(body[12:16], "fmt ")
	binary.LittleEndian.PutUint32(body[16:20], 16)
	binary.LittleEndian.PutUint16(body[20:22], 1)
	binary.LittleEndian.PutUint16(body[22:24], 1)
	binary.LittleEndian.PutUint32(body[24:28], 16000)
	binary.LittleEndian.PutUint32(body[28:32], 32000)
	binary.LittleEndian.PutUint16(body[32:34], 2)
	binary.LittleEndian.PutUint16(body[34:36], 16)
	copy(body[36:40], "data")
	binary.LittleEndian.PutUint32(body[40:44], 2)
	binary.LittleEndian.PutUint16(body[44:46], 0)
	return body
}

type integrationASRRoundTripper func(*http.Request) (*http.Response, error)

func (fn integrationASRRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func TestHandleDeepSeekASRForwardsStoredTokenAndFile(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := writeTokenStore(db, map[string]string{"deepseek": "stored-token"}); err != nil {
		t.Fatal(err)
	}
	if err := tokenconsume.EnsureSchema(db); err != nil {
		t.Fatal(err)
	}
	previousDB := cronDB
	cronDB = db
	defer func() { cronDB = previousDB }()

	wantAudio := integrationTestASRWAV()
	client := &http.Client{Transport: integrationASRRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != integrationDeepSeekASREndpoint {
			t.Fatalf("upstream URL = %s", r.URL)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer stored-token" {
			t.Fatalf("authorization = %q", got)
		}
		reader, err := r.MultipartReader()
		if err != nil {
			t.Fatalf("multipart reader: %v", err)
		}
		part, err := reader.NextPart()
		if err != nil {
			t.Fatalf("multipart part: %v", err)
		}
		if part.FormName() != "file" {
			t.Fatalf("form name = %q", part.FormName())
		}
		gotAudio, err := io.ReadAll(part)
		if err != nil {
			t.Fatalf("read audio: %v", err)
		}
		if !bytes.Equal(gotAudio, wantAudio) {
			t.Fatalf("forwarded audio differs")
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"text":"你好","request_id":"req-1","duration_ms":12}`)), Request: r}, nil
	})}
	req := httptest.NewRequest(http.MethodPost, "/api/asr", bytes.NewReader(wantAudio))
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set(integrationASRAgentHeader, "agent-a")
	rec := httptest.NewRecorder()
	handleDeepSeekASR(client).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"text":"你好"`) {
		t.Fatalf("response = %d %s", rec.Code, rec.Body.String())
	}
	var model, agentID, functionName string
	var durationMS int64
	if err := db.QueryRow(`SELECT model, agent_id, function_name, voice_duration_ms FROM token_consume_log`).Scan(&model, &agentID, &functionName, &durationMS); err != nil {
		t.Fatalf("voice usage record = %v", err)
	}
	if model != "deepseek" || agentID != "agent-a" || functionName != "语音识别" || durationMS != 12 {
		t.Fatalf("voice usage record = model %q agent %q function %q duration %d", model, agentID, functionName, durationMS)
	}
}

func TestHandleDeepSeekASRDoesNotRecordFailedRecognition(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := writeTokenStore(db, map[string]string{"deepseek": "stored-token"}); err != nil {
		t.Fatal(err)
	}
	if err := tokenconsume.EnsureSchema(db); err != nil {
		t.Fatal(err)
	}
	previousDB := cronDB
	cronDB = db
	defer func() { cronDB = previousDB }()

	client := &http.Client{Transport: integrationASRRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"upstream failed"}}`)), Request: r}, nil
	})}
	req := httptest.NewRequest(http.MethodPost, "/api/asr", bytes.NewReader(integrationTestASRWAV()))
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set(integrationASRAgentHeader, "agent-a")
	rec := httptest.NewRecorder()
	handleDeepSeekASR(client).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("failed response = %d %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM token_consume_log WHERE function_name = ?`, "语音识别").Scan(&count); err != nil {
		t.Fatalf("failed voice usage query = %v", err)
	}
	if count != 0 {
		t.Fatalf("failed recognition recorded %d voice usage rows", count)
	}
}

func TestHandleDeepSeekASRRejectsInvalidAudio(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := writeTokenStore(db, map[string]string{"deepseek": "stored-token"}); err != nil {
		t.Fatal(err)
	}
	previousDB := cronDB
	cronDB = db
	defer func() { cronDB = previousDB }()
	called := false
	client := &http.Client{Transport: integrationASRRoundTripper(func(r *http.Request) (*http.Response, error) {
		called = true
		return nil, nil
	})}
	req := httptest.NewRequest(http.MethodPost, "/api/asr", strings.NewReader("not-audio"))
	req.Header.Set("Content-Type", "audio/wav")
	req.Header.Set(integrationASRAgentHeader, "agent-a")
	rec := httptest.NewRecorder()
	handleDeepSeekASR(client).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType || called {
		t.Fatalf("invalid audio response = %d, upstream called = %v", rec.Code, called)
	}
}
