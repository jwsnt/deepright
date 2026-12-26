package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func ensureURLQueryProcessedSchema(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database is unavailable")
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS url_query_processed (
		tid TEXT PRIMARY KEY,
		agent_id TEXT NOT NULL,
		chat_id TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`); err != nil {
		return err
	}
	return nil
}

func isURLQueryTIDProcessed(db *sql.DB, tid string) (bool, error) {
	tid = strings.TrimSpace(tid)
	if tid == "" {
		return false, fmt.Errorf("tid is required")
	}
	if err := ensureURLQueryProcessedSchema(db); err != nil {
		return false, err
	}
	var exists int
	err := db.QueryRow(`SELECT 1 FROM url_query_processed WHERE tid = ?`, tid).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func claimURLQueryTID(db *sql.DB, tid, agentID, chatID string, now time.Time) (bool, error) {
	tid = strings.TrimSpace(tid)
	agentID = strings.TrimSpace(agentID)
	chatID = strings.TrimSpace(chatID)
	if tid == "" || agentID == "" || chatID == "" {
		return false, fmt.Errorf("tid, agentId and chatId are required")
	}
	if err := ensureURLQueryProcessedSchema(db); err != nil {
		return false, err
	}
	createdAt := now.UTC().Format(time.RFC3339Nano)
	result, err := db.Exec(`INSERT OR IGNORE INTO url_query_processed (tid, agent_id, chat_id, created_at) VALUES (?, ?, ?, ?)`,
		tid, agentID, chatID, createdAt)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows == 1, nil
}

func handleURLQueryTIDClaim() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var payload struct {
			TID       string `json:"tid"`
			AgentID   string `json:"agentId"`
			ChatID    string `json:"chatId"`
			CheckOnly bool   `json:"checkOnly"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeMessageInsertError(w, http.StatusBadRequest, err)
			return
		}
		db, closeFn, err := openIntegrationMessageInsertDB()
		if err != nil {
			writeMessageInsertError(w, http.StatusInternalServerError, err)
			return
		}
		defer closeFn()

		if payload.CheckOnly {
			duplicate, err := isURLQueryTIDProcessed(db, payload.TID)
			if err != nil {
				writeMessageInsertError(w, http.StatusBadRequest, err)
				return
			}
			writeMessageInsertJSON(w, http.StatusOK, map[string]interface{}{
				"status": 0,
				"data": map[string]interface{}{
					"claimed":   false,
					"duplicate": duplicate,
				},
			})
			return
		}

		claimed, err := claimURLQueryTID(db, payload.TID, payload.AgentID, payload.ChatID, time.Now())
		if err != nil {
			writeMessageInsertError(w, http.StatusBadRequest, err)
			return
		}
		writeMessageInsertJSON(w, http.StatusOK, map[string]interface{}{
			"status": 0,
			"data": map[string]interface{}{
				"claimed":   claimed,
				"duplicate": !claimed,
			},
		})
	}
}
