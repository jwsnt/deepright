package sharedutil

import (
	"database/sql"
	"fmt"
	"strings"
)

// EnsureKnowledgeRequestLockTable creates the knowledge_update_lock table
// and ensures the singleton row exists. This is shared between proxy and integration.
func EnsureKnowledgeRequestLockTable(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("nil sqlite db")
	}
	if err := ensureKnowledgeRequestLockTableSchema(db); err != nil {
		return err
	}
	return EnsureKnowledgeRequestLockRow(db, "")
}

// EnsureKnowledgeRequestLockTableTx creates the lock table within a transaction.
func EnsureKnowledgeRequestLockTableTx(tx *sql.Tx) error {
	if tx == nil {
		return fmt.Errorf("nil sqlite tx")
	}
	if err := ensureKnowledgeRequestLockTableSchemaTx(tx); err != nil {
		return err
	}
	return EnsureKnowledgeRequestLockRowTx(tx, "")
}

func EnsureKnowledgeRequestLockRow(db *sql.DB, agentID string) error {
	if db == nil {
		return fmt.Errorf("nil sqlite db")
	}
	if err := ensureKnowledgeRequestLockTableSchema(db); err != nil {
		return err
	}
	if _, err := db.Exec(`
		INSERT OR IGNORE INTO knowledge_update_lock(agent_id, last_requested_at) VALUES (?, 0)
	`, normalizeKnowledgeLockAgentID(agentID)); err != nil {
		return fmt.Errorf("init knowledge_update_lock row: %w", err)
	}
	return nil
}

func EnsureKnowledgeRequestLockRowTx(tx *sql.Tx, agentID string) error {
	if tx == nil {
		return fmt.Errorf("nil sqlite tx")
	}
	if err := ensureKnowledgeRequestLockTableSchemaTx(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO knowledge_update_lock(agent_id, last_requested_at) VALUES (?, 0)
	`, normalizeKnowledgeLockAgentID(agentID)); err != nil {
		return fmt.Errorf("init knowledge_update_lock row: %w", err)
	}
	return nil
}

func normalizeKnowledgeLockAgentID(agentID string) string {
	return strings.TrimSpace(agentID)
}

func ensureKnowledgeRequestLockTableSchema(db schemaExecer) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS knowledge_update_lock (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			agent_id TEXT NOT NULL UNIQUE,
			last_requested_at INTEGER NOT NULL DEFAULT 0
		)
	`)
	if err != nil {
		return fmt.Errorf("create knowledge_update_lock: %w", err)
	}
	return nil
}

func ensureKnowledgeRequestLockTableSchemaTx(tx *sql.Tx) error {
	return ensureKnowledgeRequestLockTableSchema(tx)
}

type schemaExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}
