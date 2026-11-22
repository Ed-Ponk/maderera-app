package usecases

import (
	"context"

	"github.com/google/uuid"

	"maderera/backend/internal/notifications/repositories"
)

type ProcessOutboxUseCase struct {
	repo repositories.AlertRepository
}

func NewProcessOutboxUseCase(repo repositories.AlertRepository) *ProcessOutboxUseCase {
	return &ProcessOutboxUseCase{repo: repo}
}

func (uc *ProcessOutboxUseCase) Execute(ctx context.Context, batchSize int) (int, error) {
	events, err := uc.repo.FetchPendingOutbox(ctx, batchSize)
	if err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return 0, nil
	}

	ids := make([]uuid.UUID, len(events))
	for i, e := range events {
		ids[i] = e.ID
		// Aquí se despacha a canales adicionales si existieran (ej. webhook o WhatsApp en Fase 8)
	}

	if err := uc.repo.MarkOutboxProcessed(ctx, ids); err != nil {
		return 0, err
	}

	return len(ids), nil
}
