package domain

import (
	"reflect"
	"time"

	"github.com/google/uuid"
)

// ActorInfo representa los metadatos del actor que ejecuta la acción sensible.
type ActorInfo struct {
	ID        *uuid.UUID
	Role      string
	IPAddress string
	UserAgent string
}

// sensitiveFields define campos que NUNCA deben registrarse en los diffs de auditoría
// para prevenir fugas de secretos (hashes de contraseñas, claves temporales, tokens, etc.)
var sensitiveFields = map[string]bool{
	"password_hash":      true,
	"password":           true,
	"temporary_password": true,
	"token":              true,
	"refresh_token":      true,
	"token_hash":         true,
	"access_token":       true,
}

// BuildEntryFromDiff genera un AuditEntry calculando el delta exacto entre
// el estado previo (before) y el estado resultante (after).
// Solo los campos modificados, agregados o eliminados se persisten en OldData y NewData.
// Los campos sensibles son automáticamente omitidos.
func BuildEntryFromDiff(
	action string,
	actor *ActorInfo,
	entityType, entityID string,
	warehouseID *uuid.UUID,
	before, after map[string]interface{},
) *AuditEntry {
	oldDiff := make(map[string]interface{})
	newDiff := make(map[string]interface{})

	// 1. Detectar campos modificados o eliminados respecto a before
	for k, vOld := range before {
		if sensitiveFields[k] {
			continue
		}
		if vNew, exists := after[k]; exists {
			if !reflect.DeepEqual(vOld, vNew) {
				oldDiff[k] = vOld
				newDiff[k] = vNew
			}
		} else {
			oldDiff[k] = vOld
			newDiff[k] = nil
		}
	}

	// 2. Detectar campos nuevos agregados en after
	for k, vNew := range after {
		if sensitiveFields[k] {
			continue
		}
		if _, exists := before[k]; !exists {
			oldDiff[k] = nil
			newDiff[k] = vNew
		}
	}

	var actorID *uuid.UUID
	var actorRole, ipAddress, userAgent string
	if actor != nil {
		actorID = actor.ID
		actorRole = actor.Role
		ipAddress = actor.IPAddress
		userAgent = actor.UserAgent
	}

	return &AuditEntry{
		ID:          uuid.New(),
		Action:      action,
		ActorID:     actorID,
		ActorRole:   actorRole,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		EntityType:  entityType,
		EntityID:    entityID,
		WarehouseID: warehouseID,
		OldData:     oldDiff,
		NewData:     newDiff,
		CreatedAt:   time.Now().UTC(),
	}
}
