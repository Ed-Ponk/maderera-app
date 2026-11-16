package domain_test

import (
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/audit/domain"
)

func TestAuditLog_BuildEntryFromDiff(t *testing.T) {
	actorID := uuid.New()
	actor := &domain.ActorInfo{
		ID:        &actorID,
		Role:      "dueño",
		IPAddress: "192.168.1.50",
		UserAgent: "Mozilla/5.0 Unit Test",
	}

	warehouseID := uuid.New()

	before := map[string]interface{}{
		"role_id":    "ventas",
		"is_active":  true,
		"first_name": "Arnold",
		"address":    "Calle 1",
	}

	after := map[string]interface{}{
		"role_id":    "administrativo", // Modificado
		"is_active":  true,             // Sin cambios (no debe entrar al diff)
		"first_name": "Arnold",        // Sin cambios (no debe entrar al diff)
		"phone":      "999888777",     // Agregado
		// address fue eliminado de after
	}

	entry := domain.BuildEntryFromDiff(
		"user.updated",
		actor,
		"user",
		"user-123",
		&warehouseID,
		before,
		after,
	)

	if entry.Action != "user.updated" {
		t.Errorf("accion esperada 'user.updated', obtuvo '%s'", entry.Action)
	}
	if entry.ActorID == nil || *entry.ActorID != actorID {
		t.Errorf("actor_id invalido")
	}
	if entry.ActorRole != "dueño" {
		t.Errorf("actor_role esperado 'dueño', obtuvo '%s'", entry.ActorRole)
	}

	// Validar que solo los campos que cambiaron estén presentes en OldData y NewData
	if _, exists := entry.OldData["is_active"]; exists {
		t.Errorf("is_active no cambio, no debio incluirse en OldData")
	}
	if _, exists := entry.NewData["is_active"]; exists {
		t.Errorf("is_active no cambio, no debio incluirse en NewData")
	}

	// Campo modificado
	if entry.OldData["role_id"] != "ventas" || entry.NewData["role_id"] != "administrativo" {
		t.Errorf("role_id diff incorrecto: old=%v, new=%v", entry.OldData["role_id"], entry.NewData["role_id"])
	}

	// Campo nuevo
	if entry.OldData["phone"] != nil || entry.NewData["phone"] != "999888777" {
		t.Errorf("phone diff incorrecto: old=%v, new=%v", entry.OldData["phone"], entry.NewData["phone"])
	}

	// Campo eliminado
	if entry.OldData["address"] != "Calle 1" || entry.NewData["address"] != nil {
		t.Errorf("address diff incorrecto: old=%v, new=%v", entry.OldData["address"], entry.NewData["address"])
	}
}
