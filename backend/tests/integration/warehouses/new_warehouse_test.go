package warehouses_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestInvariant_AddNewWarehouse_DynamicExecution(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// Invariante 2.6: Agregar una nueva sede dinámicamente como dato puro
	newWarehouseID := uuid.New()
	newWarehouse := &domain.Warehouse{
		ID:       newWarehouseID,
		Code:     "PIURA_NORTE",
		Name:     "Sede Piura Norte",
		Address:  "Carretera Panamericana Norte Km 4, Piura",
		IsMain:   false,
		IsActive: true,
	}

	if err := env.Identity.WarehouseRepo.Create(env.Ctx, newWarehouse); err != nil {
		t.Fatalf("error creando nueva sede como dato: %v", err)
	}

	// Crear usuario y asignarle la nueva sede
	hash, _ := auth.HashPassword("ClaveSegura2026!")
	user := &domain.User{
		ID:                 uuid.New(),
		Email:              "admin.piura@madererasjt.pe",
		FullName:           "Admin Piura Norte",
		PasswordHash:       hash,
		RoleID:             "administrativo",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}
	if err := env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, user.ID, []uuid.UUID{newWarehouseID}); err != nil {
		t.Fatalf("error asignando nueva sede a usuario: %v", err)
	}

	token, _ := auth.GenerateAccessToken(user.ID, user.Email, user.RoleID, user.TokenVersion, env.Config.JWTSecret, 15*time.Minute)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", newWarehouseID), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	env.Router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 consultando nueva sede dinamica, obtuvo %d: %s", rec.Code, rec.Body.String())
	}
}
