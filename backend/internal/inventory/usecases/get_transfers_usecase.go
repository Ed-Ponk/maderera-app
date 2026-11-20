package usecases

import (
	"context"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	apperrors "maderera/backend/platform/errors"
)

type TransferLineDTO struct {
	ID                    uuid.UUID `json:"id"`
	VariantID             uuid.UUID `json:"variant_id"`
	QuantityDispatched    int       `json:"quantity_dispatched"`
	QuantityReceived      *int      `json:"quantity_received,omitempty"`
	DifferenceReason      *string   `json:"difference_reason,omitempty"`
	DifferenceObservation string    `json:"difference_observation,omitempty"`
	UnitCost              *string   `json:"unit_cost,omitempty"` // Oculto para Ventas y Encargado
}

type TransferDTO struct {
	ID                     uuid.UUID         `json:"id"`
	OriginWarehouseID      uuid.UUID         `json:"origin_warehouse_id"`
	DestinationWarehouseID uuid.UUID         `json:"destination_warehouse_id"`
	Status                 string            `json:"status"`
	DispatchDocumentID     uuid.UUID         `json:"dispatch_document_id"`
	ReceiveDocumentID      *uuid.UUID        `json:"receive_document_id,omitempty"`
	CancelDocumentID       *uuid.UUID        `json:"cancel_document_id,omitempty"`
	DispatchedAt           string            `json:"dispatched_at"`
	ReceivedAt             *string           `json:"received_at,omitempty"`
	CancelledAt            *string           `json:"cancelled_at,omitempty"`
	Lines                  []TransferLineDTO `json:"lines"`
}

type GetTransferUseCase struct {
	repo InventoryRepository
}

func NewGetTransferUseCase(repo InventoryRepository) *GetTransferUseCase {
	return &GetTransferUseCase{repo: repo}
}

func (uc *GetTransferUseCase) Execute(ctx context.Context, actorRole string, actorWarehouseIDs []uuid.UUID, transferID uuid.UUID) (*TransferDTO, error) {
	transfer, err := uc.repo.GetTransferByID(ctx, transferID)
	if err != nil {
		return nil, err
	}
	if transfer == nil {
		return nil, apperrors.New(apperrors.CodeNotFound)
	}

	// Verificar alcance de sede (debe tener alcance sobre origen o destino, salvo rol global)
	if !identitydomain.IsGlobalRole(actorRole) {
		inScope := false
		for _, wID := range actorWarehouseIDs {
			if wID == transfer.OriginWarehouseID || wID == transfer.DestinationWarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	canViewCosts := identitydomain.HasPermission(actorRole, identitydomain.PermissionViewCosts)
	dto := toTransferDTO(transfer, canViewCosts)
	return &dto, nil
}

type ListTransfersUseCase struct {
	repo InventoryRepository
}

func NewListTransfersUseCase(repo InventoryRepository) *ListTransfersUseCase {
	return &ListTransfersUseCase{repo: repo}
}

func (uc *ListTransfersUseCase) Execute(ctx context.Context, actorRole string, actorWarehouseIDs []uuid.UUID, warehouseID *uuid.UUID, status *domain.TransferStatus, limit, offset int) ([]TransferDTO, error) {
	// Si no es rol global y filtra por sede, verificar que esté en alcance
	if !identitydomain.IsGlobalRole(actorRole) {
		if warehouseID != nil {
			inScope := false
			for _, wID := range actorWarehouseIDs {
				if wID == *warehouseID {
					inScope = true
					break
				}
			}
			if !inScope {
				return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
			}
		}
	}

	transfers, err := uc.repo.ListTransfers(ctx, warehouseID, status, limit, offset)
	if err != nil {
		return nil, err
	}

	canViewCosts := identitydomain.HasPermission(actorRole, identitydomain.PermissionViewCosts)
	result := make([]TransferDTO, 0, len(transfers))
	for _, t := range transfers {
		// Filtrar solo las que caen en el alcance del usuario si no es global
		if !identitydomain.IsGlobalRole(actorRole) {
			inScope := false
			for _, wID := range actorWarehouseIDs {
				if wID == t.OriginWarehouseID || wID == t.DestinationWarehouseID {
					inScope = true
					break
				}
			}
			if !inScope {
				continue
			}
		}
		result = append(result, toTransferDTO(&t, canViewCosts))
	}

	return result, nil
}

func toTransferDTO(t *domain.Transfer, canViewCosts bool) TransferDTO {
	lines := make([]TransferLineDTO, len(t.Lines))
	for i, l := range t.Lines {
		var diffReasonStr *string
		if l.DifferenceReason != nil {
			s := string(*l.DifferenceReason)
			diffReasonStr = &s
		}
		var unitCost *string
		if canViewCosts {
			unitCost = l.UnitCost
		}

		lines[i] = TransferLineDTO{
			ID:                    l.ID,
			VariantID:             l.VariantID,
			QuantityDispatched:    l.QuantityDispatched,
			QuantityReceived:      l.QuantityReceived,
			DifferenceReason:      diffReasonStr,
			DifferenceObservation: l.DifferenceObservation,
			UnitCost:              unitCost,
		}
	}

	var recAt, cancAt *string
	if t.ReceivedAt != nil {
		s := t.ReceivedAt.Format("2006-01-02T15:04:05Z07:00")
		recAt = &s
	}
	if t.CancelledAt != nil {
		s := t.CancelledAt.Format("2006-01-02T15:04:05Z07:00")
		cancAt = &s
	}

	return TransferDTO{
		ID:                     t.ID,
		OriginWarehouseID:      t.OriginWarehouseID,
		DestinationWarehouseID: t.DestinationWarehouseID,
		Status:                 string(t.Status),
		DispatchDocumentID:     t.DispatchDocumentID,
		ReceiveDocumentID:      t.ReceiveDocumentID,
		CancelDocumentID:       t.CancelDocumentID,
		DispatchedAt:           t.DispatchedAt.Format("2006-01-02T15:04:05Z07:00"),
		ReceivedAt:             recAt,
		CancelledAt:            cancAt,
		Lines:                  lines,
	}
}
