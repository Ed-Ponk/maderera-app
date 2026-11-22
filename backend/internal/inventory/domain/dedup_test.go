package domain_test

import (
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
)

func TestDedupKeys_DeterministicFormat(t *testing.T) {
	wID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	vID := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	expectedNeg := "negative_stock:11111111-1111-1111-1111-111111111111:22222222-2222-2222-2222-222222222222"
	if got := domain.DedupKeyNegativeStock(wID, vID); got != expectedNeg {
		t.Errorf("DedupKeyNegativeStock esperado '%s', obtuvo '%s'", expectedNeg, got)
	}

	expectedMin := "min_stock:11111111-1111-1111-1111-111111111111:22222222-2222-2222-2222-222222222222"
	if got := domain.DedupKeyMinStock(wID, vID); got != expectedMin {
		t.Errorf("DedupKeyMinStock esperado '%s', obtuvo '%s'", expectedMin, got)
	}

	expectedRec := "reconciliation:11111111-1111-1111-1111-111111111111:22222222-2222-2222-2222-222222222222"
	if got := domain.DedupKeyReconciliation(wID, vID); got != expectedRec {
		t.Errorf("DedupKeyReconciliation esperado '%s', obtuvo '%s'", expectedRec, got)
	}

	expectedReg := "regularized_stock:11111111-1111-1111-1111-111111111111:22222222-2222-2222-2222-222222222222"
	if got := domain.DedupKeyRegularizedStock(wID, vID); got != expectedReg {
		t.Errorf("DedupKeyRegularizedStock esperado '%s', obtuvo '%s'", expectedReg, got)
	}
}
