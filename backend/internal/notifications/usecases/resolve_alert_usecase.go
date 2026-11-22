package usecases

import (
	"context"

	"github.com/google/uuid"

	auditdomain "maderera/backend/internal/audit/domain"
	auditrepos "maderera/backend/internal/audit/repositories"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/notifications/repositories"
	apperrors "maderera/backend/platform/errors"
)

type ResolveAlertInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	AlertID           uuid.UUID
	IPAddress         string
	UserAgent         string
}

type ResolveAlertUseCase struct {
	alertRepo repositories.AlertRepository
	auditRepo auditrepos.AuditRepository
}

func NewResolveAlertUseCase(alertRepo repositories.AlertRepository, auditRepo auditrepos.AuditRepository) *ResolveAlertUseCase {
	return &ResolveAlertUseCase{
		alertRepo: alertRepo,
		auditRepo: auditRepo,
	}
}

func (uc *ResolveAlertUseCase) Execute(ctx context.Context, input ResolveAlertInput) error {
	// 1. RBAC: Solo Dueño y Administrativo pueden resolver alertas manualmente
	normRole := identitydomain.NormalizeRole(input.ActorRole)
	if normRole != identitydomain.RoleDueno && normRole != identitydomain.RoleAdministrativo {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Obtener alerta para validar existencia y alcance de sede
	alert, err := uc.alertRepo.GetAlertByID(ctx, input.AlertID)
	if err != nil {
		return err
	}

	if !identitydomain.IsGlobalRole(input.ActorRole) {
		if whRaw, ok := alert.Payload["warehouse_id"]; ok {
			if whStr, isStr := whRaw.(string); isStr {
				if whID, parseErr := uuid.Parse(whStr); parseErr == nil {
					inScope := false
					for _, allowedID := range input.ActorWarehouseIDs {
						if allowedID == whID {
							inScope = true
							break
						}
					}
					if !inScope {
						return apperrors.New(apperrors.CodeWarehouseOutOfScope)
					}
				}
			}
		}
	}

	// 3. Resolver la alerta en base de datos
	if err := uc.alertRepo.ResolveAlert(ctx, input.AlertID, input.ActorID); err != nil {
		return err
	}

	// 4. Registro de auditoría
	if uc.auditRepo != nil {
		var whID *uuid.UUID
		if whRaw, ok := alert.Payload["warehouse_id"]; ok {
			if whStr, isStr := whRaw.(string); isStr {
				if parsed, parseErr := uuid.Parse(whStr); parseErr == nil {
					whID = &parsed
				}
			}
		}

		_ = uc.auditRepo.Insert(ctx, &auditdomain.AuditEntry{
			Action:      "alert.resolved",
			ActorID:     &input.ActorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "alert",
			EntityID:    input.AlertID.String(),
			WarehouseID: whID,
			OldData: map[string]any{
				"resolved_at": alert.ResolvedAt,
				"resolved_by": alert.ResolvedBy,
			},
			NewData: map[string]any{
				"resolved_by": input.ActorID,
				"alert_type":  alert.AlertType,
			},
		})
	}

	return nil
}
