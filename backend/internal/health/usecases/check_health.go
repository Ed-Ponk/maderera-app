package healthusecases

import (
	"context"

	healthdomain "maderera/backend/internal/health/domain"
)

type HealthChecker interface {
	PingDatabase(ctx context.Context) error
}

type CheckHealthUseCase struct {
	checker HealthChecker
}

func NewCheckHealthUseCase(checker HealthChecker) *CheckHealthUseCase {
	return &CheckHealthUseCase{checker: checker}
}

func (uc *CheckHealthUseCase) Execute(ctx context.Context) healthdomain.SystemHealth {
	health := healthdomain.SystemHealth{
		Status:   healthdomain.StatusOk,
		Database: healthdomain.StatusOk,
	}

	if err := uc.checker.PingDatabase(ctx); err != nil {
		health.Status = healthdomain.StatusDegraded
		health.Database = healthdomain.StatusError
	}

	return health
}
