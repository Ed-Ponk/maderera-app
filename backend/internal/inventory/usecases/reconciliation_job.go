package usecases

import (
	"context"
	"encoding/json"

	"maderera/backend/internal/inventory/domain"
)

// ReconciliationJob implementa el job de conciliación nocturna de inventario.
// Cumple estrictamente con las reglas de negocio de Fase 4:
// 1. Ejecuta la consulta bajo aislamiento REPEATABLE READ READ ONLY garantizando snapshot determinista sin locks.
// 2. NUNCA aplica correcciones automáticas sobre stock_balances.
// 3. Emite alertas y eventos outbox deduplicados utilizando la clave canónica centralizada.
type ReconciliationJob struct {
	repo InventoryRepository
}

func NewReconciliationJob(repo InventoryRepository) *ReconciliationJob {
	return &ReconciliationJob{repo: repo}
}

func (j *ReconciliationJob) Run(ctx context.Context) (*ReconciliationReport, error) {
	discrepancies, err := j.repo.ExecuteReconciliation(ctx)
	if err != nil {
		return nil, err
	}

	alertsCount := 0
	for _, disc := range discrepancies {
		dedupKey := domain.DedupKeyReconciliation(disc.WarehouseID, disc.VariantID)
		payload, err := json.Marshal(disc)
		if err != nil {
			return nil, err
		}
		if err := j.repo.CreateReconciliationAlert(ctx, disc.WarehouseID, dedupKey, payload); err != nil {
			return nil, err
		}
		alertsCount++
	}

	return &ReconciliationReport{
		TotalDiscrepancies: len(discrepancies),
		AlertsEmitted:      alertsCount,
		Discrepancies:      discrepancies,
	}, nil
}
