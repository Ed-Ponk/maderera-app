package domain

import (
	"time"

	"github.com/google/uuid"
)

type AlertType string

const (
	AlertTypeMinStock        AlertType = "stock_minimo"
	AlertTypeNegativeStock   AlertType = "stock_negativo"
	AlertTypeTransferDiff    AlertType = "diferencia_transferencia"
	AlertTypeReconciliation  AlertType = "conciliacion"
)

type AlertSeverity string

const (
	SeverityInfo     AlertSeverity = "info"
	SeverityWarning  AlertSeverity = "warning"
	SeverityCritical AlertSeverity = "critical"
)

type Alert struct {
	ID         uuid.UUID      `json:"id"`
	AlertType  string         `json:"alert_type"`
	DedupKey   *string        `json:"dedup_key,omitempty"`
	Severity   string         `json:"severity"`
	Payload    map[string]any `json:"payload"`
	ResolvedAt *time.Time     `json:"resolved_at,omitempty"`
	ResolvedBy *uuid.UUID     `json:"resolved_by,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

type OutboxStatus string

const (
	OutboxPending   OutboxStatus = "pending"
	OutboxPublished OutboxStatus = "published"
	OutboxFailed    OutboxStatus = "failed"
)

type OutboxEvent struct {
	ID          uuid.UUID      `json:"id"`
	EventType   string         `json:"event_type"`
	DedupKey    *string        `json:"dedup_key,omitempty"`
	Payload     map[string]any `json:"payload"`
	Status      OutboxStatus   `json:"status"`
	CreatedAt   time.Time      `json:"created_at"`
	ProcessedAt *time.Time     `json:"processed_at,omitempty"`
}
