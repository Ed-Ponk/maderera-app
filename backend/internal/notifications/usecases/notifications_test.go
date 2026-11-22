package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	auditdomain "maderera/backend/internal/audit/domain"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/notifications/domain"
	"maderera/backend/internal/notifications/usecases"
	"maderera/backend/platform/db"
	apperrors "maderera/backend/platform/errors"
)

// Mock AlertRepository
type mockAlertRepo struct {
	alerts  map[uuid.UUID]*domain.Alert
	outbox  []domain.OutboxEvent
	resolveFn func(ctx context.Context, id uuid.UUID, resolvedBy uuid.UUID) error
}

func newMockAlertRepo() *mockAlertRepo {
	return &mockAlertRepo{
		alerts: make(map[uuid.UUID]*domain.Alert),
	}
}

func (m *mockAlertRepo) ListAlerts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, severity, alertType string, unresolvedOnly bool, limit, offset int) ([]domain.Alert, int, error) {
	var list []domain.Alert
	for _, a := range m.alerts {
		if unresolvedOnly && a.ResolvedAt != nil {
			continue
		}
		list = append(list, *a)
	}
	return list, len(list), nil
}

func (m *mockAlertRepo) GetAlertByID(ctx context.Context, id uuid.UUID) (*domain.Alert, error) {
	a, ok := m.alerts[id]
	if !ok {
		return nil, apperrors.New(apperrors.CodeNotFound)
	}
	return a, nil
}

func (m *mockAlertRepo) ResolveAlert(ctx context.Context, id uuid.UUID, resolvedBy uuid.UUID) error {
	if m.resolveFn != nil {
		return m.resolveFn(ctx, id, resolvedBy)
	}
	a, ok := m.alerts[id]
	if !ok {
		return apperrors.New(apperrors.CodeNotFound)
	}
	now := time.Now()
	a.ResolvedAt = &now
	a.ResolvedBy = &resolvedBy
	return nil
}

func (m *mockAlertRepo) CountUnreadAlerts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID) (int, error) {
	count := 0
	for _, a := range m.alerts {
		if a.ResolvedAt == nil {
			count++
		}
	}
	return count, nil
}

func (m *mockAlertRepo) FetchPendingOutbox(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	return m.outbox, nil
}

func (m *mockAlertRepo) MarkOutboxProcessed(ctx context.Context, ids []uuid.UUID) error {
	return nil
}

// Mock AuditRepository
type mockAuditRepo struct {
	entries []auditdomain.AuditEntry
}

func (m *mockAuditRepo) Insert(ctx context.Context, entry *auditdomain.AuditEntry) error {
	m.entries = append(m.entries, *entry)
	return nil
}

func (m *mockAuditRepo) InsertTx(ctx context.Context, tx db.Tx, entry *auditdomain.AuditEntry) error {
	m.entries = append(m.entries, *entry)
	return nil
}

func TestResolveAlertUseCase_RBAC_And_Scope(t *testing.T) {
	repo := newMockAlertRepo()
	audit := &mockAuditRepo{}
	uc := usecases.NewResolveAlertUseCase(repo, audit)

	ctx := context.Background()
	whID := uuid.New()
	alertID := uuid.New()

	repo.alerts[alertID] = &domain.Alert{
		ID:        alertID,
		AlertType: string(domain.AlertTypeNegativeStock),
		Severity:  string(domain.SeverityWarning),
		Payload: map[string]any{
			"warehouse_id": whID.String(),
		},
	}

	// 1. Rol no autorizado (encargado_almacen) -> 403 PermissionDenied
	err := uc.Execute(ctx, usecases.ResolveAlertInput{
		ActorID:           uuid.New(),
		ActorRole:         identitydomain.RoleEncargadoAlmacen,
		ActorWarehouseIDs: []uuid.UUID{whID},
		AlertID:           alertID,
	})
	if err == nil {
		t.Fatalf("se esperaba error 403 para encargado de almacen")
	}
	if appErr, ok := err.(*apperrors.DomainError); !ok || appErr.Code != apperrors.CodePermissionDenied {
		t.Errorf("codigo esperado %s, obtuvo %v", apperrors.CodePermissionDenied, err)
	}

	// 2. Administrativo con sede fuera de alcance -> 403 WarehouseOutOfScope
	otherWhID := uuid.New()
	err = uc.Execute(ctx, usecases.ResolveAlertInput{
		ActorID:           uuid.New(),
		ActorRole:         identitydomain.RoleAdministrativo,
		ActorWarehouseIDs: []uuid.UUID{otherWhID},
		AlertID:           alertID,
	})
	if err == nil {
		t.Fatalf("se esperaba error para sede fuera de alcance")
	}
	if appErr, ok := err.(*apperrors.DomainError); !ok || appErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Errorf("codigo esperado %s, obtuvo %v", apperrors.CodeWarehouseOutOfScope, err)
	}

	// 3. Dueño (global) -> Éxito y auditoría
	ownerID := uuid.New()
	err = uc.Execute(ctx, usecases.ResolveAlertInput{
		ActorID:           ownerID,
		ActorRole:         identitydomain.RoleDueno,
		ActorWarehouseIDs: []uuid.UUID{otherWhID},
		AlertID:           alertID,
	})
	if err != nil {
		t.Fatalf("se esperaba resolucion exitosa para dueno, obtuvo: %v", err)
	}

	alert := repo.alerts[alertID]
	if alert.ResolvedAt == nil || alert.ResolvedBy == nil || *alert.ResolvedBy != ownerID {
		t.Errorf("alerta no fue marcada como resuelta con resolved_by del actor: %+v", alert)
	}
	if len(audit.entries) == 0 {
		t.Errorf("se esperaba registro en auditoria")
	}
}

func TestListAlertsUseCase_RBAC(t *testing.T) {
	repo := newMockAlertRepo()
	uc := usecases.NewListAlertsUseCase(repo)

	ctx := context.Background()

	// Rol ventas -> PermissionDenied
	_, err := uc.Execute(ctx, usecases.ListAlertsInput{
		ActorID:   uuid.New(),
		ActorRole: identitydomain.RoleVentas,
	})
	if err == nil {
		t.Fatalf("se esperaba error 403 para ventas")
	}
	if appErr, ok := err.(*apperrors.DomainError); !ok || appErr.Code != apperrors.CodePermissionDenied {
		t.Errorf("codigo esperado %s, obtuvo %v", apperrors.CodePermissionDenied, err)
	}
}
