package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	auditdomain "maderera/backend/internal/audit/domain"
	auditrepos "maderera/backend/internal/audit/repositories"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/imports/domain"
	"maderera/backend/internal/imports/repositories"
	inventoryusecases "maderera/backend/internal/inventory/usecases"
	apperrors "maderera/backend/platform/errors"
)

type ConfirmImportInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	BatchID           uuid.UUID
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type ConfirmImportResult struct {
	BatchID    uuid.UUID `json:"batch_id"`
	DocumentID uuid.UUID `json:"document_id"`
	TotalLines int       `json:"total_lines"`
	CreatedAt  time.Time `json:"created_at"`
}

type ConfirmImportUseCase struct {
	batchRepo       repositories.BatchRepository
	openingExecutor InventoryOpeningExecutor
	warehouseLocker WarehouseLocker
	auditRepo       auditrepos.AuditRepository
}

func NewConfirmImportUseCase(
	batchRepo repositories.BatchRepository,
	openingExecutor InventoryOpeningExecutor,
	warehouseLocker WarehouseLocker,
	auditRepo auditrepos.AuditRepository,
) *ConfirmImportUseCase {
	return &ConfirmImportUseCase{
		batchRepo:       batchRepo,
		openingExecutor: openingExecutor,
		warehouseLocker: warehouseLocker,
		auditRepo:       auditRepo,
	}
}

func (uc *ConfirmImportUseCase) Execute(ctx context.Context, input ConfirmImportInput) (*ConfirmImportResult, error) {
	// 1. RBAC: Solo Dueño y Administrativo tienen permiso de confirmar apertura
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionImportOpening) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Cargar lote
	batch, err := uc.batchRepo.GetBatchByID(ctx, input.BatchID)
	if err != nil {
		return nil, err
	}

	if batch.Status == domain.BatchStatusConfirmado {
		// Idempotencia a nivel de lote: si ya fue confirmado, retornar éxito
		docID := uuid.Nil
		if batch.MovementDocumentID != nil {
			docID = *batch.MovementDocumentID
		}
		return &ConfirmImportResult{
			BatchID:    batch.ID,
			DocumentID: docID,
			CreatedAt:  batch.CreatedAt,
		}, nil
	}

	if batch.Status != domain.BatchStatusVistaPrevia {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el lote no se encuentra en estado de vista previa para ser confirmado")
	}

	// 3. Control de alcance por sede para Administrativo
	if !identitydomain.IsGlobalRole(input.ActorRole) {
		inScope := false
		for _, wID := range input.ActorWarehouseIDs {
			if wID == batch.WarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 4. Bloqueo exclusivo de sede para serializar aperturas
	if uc.warehouseLocker != nil {
		if err := uc.warehouseLocker.LockWarehouse(ctx, batch.WarehouseID); err != nil {
			return nil, fmt.Errorf("error bloqueando sede para confirmacion de apertura: %w", err)
		}
	}

	// 5. Cargar filas del lote
	rows, err := uc.batchRepo.GetBatchRows(ctx, batch.ID)
	if err != nil {
		return nil, fmt.Errorf("error cargando filas del lote: %w", err)
	}

	if len(rows) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el lote no contiene filas para importar")
	}

	lines := make([]inventoryusecases.LineItemInput, 0, len(rows))
	for _, r := range rows {
		if r.Status != domain.RowStatusValida || r.VariantID == nil || r.Quantity == nil {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, fmt.Sprintf("la fila %d contiene inconsistencias y no puede importarse", r.RowNumber))
		}

		lines = append(lines, inventoryusecases.LineItemInput{
			VariantID: *r.VariantID,
			Quantity:  *r.Quantity,
			UnitCost:  r.UnitCost,
		})
	}

	// 6. Ejecutar movimiento 'apertura' en el módulo inventory
	res, err := uc.openingExecutor.Execute(ctx, inventoryusecases.ImportOpeningInput{
		ActorID:           input.ActorID,
		ActorRole:         input.ActorRole,
		ActorWarehouseIDs: input.ActorWarehouseIDs,
		WarehouseID:       batch.WarehouseID,
		ReasonCode:        "apertura_inventario",
		Observations:      fmt.Sprintf("Carga inicial desde archivo: %s", batch.FileName),
		Lines:             lines,
		IdempotencyKey:    input.IdempotencyKey,
		Endpoint:          input.Endpoint,
		RequestHash:       input.RequestHash,
		IPAddress:         input.IPAddress,
		UserAgent:         input.UserAgent,
	})
	if err != nil {
		return nil, err
	}

	// 7. Actualizar estado del lote a 'confirmado' y filas a 'importada'
	if err := uc.batchRepo.UpdateBatchStatus(ctx, batch.ID, domain.BatchStatusConfirmado, &input.ActorID, &res.DocumentID); err != nil {
		return nil, fmt.Errorf("error actualizando estado del lote a confirmado: %w", err)
	}

	_ = uc.batchRepo.UpdateBatchRowsStatus(ctx, batch.ID, domain.RowStatusImportada)

	// 8. Registro de auditoría
	if uc.auditRepo != nil {
		_ = uc.auditRepo.Insert(ctx, &auditdomain.AuditEntry{
			Action:      "import.opening_confirmed",
			ActorID:     &input.ActorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "import_batch",
			EntityID:    batch.ID.String(),
			WarehouseID: &batch.WarehouseID,
			NewData: map[string]any{
				"batch_id":             batch.ID,
				"movement_document_id": res.DocumentID,
				"total_lines":          res.TotalLines,
				"file_name":            batch.FileName,
			},
		})
	}

	return &ConfirmImportResult{
		BatchID:    batch.ID,
		DocumentID: res.DocumentID,
		TotalLines: res.TotalLines,
		CreatedAt:  res.CreatedAt,
	}, nil
}
