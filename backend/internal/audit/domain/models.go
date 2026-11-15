package domain

import (
	"time"

	"github.com/google/uuid"
)

type AuditEntry struct {
	ID          uuid.UUID
	Action      string
	ActorID     *uuid.UUID
	ActorRole   string
	IPAddress   string
	UserAgent   string
	EntityType  string
	EntityID    string
	WarehouseID *uuid.UUID
	OldData     map[string]interface{}
	NewData     map[string]interface{}
	CreatedAt   time.Time
}
