package identity_test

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

func TestAuth_ImmediateRevocation_UserInactive(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Obtener una sede válida
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("no hay sedes disponibles")
	}
	warehouseID := warehouses[0].ID

	// 2. Crear usuario activo con sede asignada
	userID := uuid.New()
	hash, _ := auth.HashPassword("ClaveSegura2026!")
	user := &domain.User{
		ID:                 userID,
		Email:              "empleado.activo@madererasjt.pe",
		FullName:           "Empleado Activo",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{warehouseID})

	// 3. Generar JWT válido (15 minutos)
	token, err := auth.GenerateAccessToken(user.ID, user.Email, user.RoleID, user.TokenVersion, env.Config.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("error generando token: %v", err)
	}

	// 4. Petición previa -> 200 OK
	req1 := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	req1.Header.Set("Authorization", "Bearer "+token)
	rec1 := httptest.NewRecorder()
	env.Router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("peticion inicial debio ser 200, obtuvo %d: %s", rec1.Code, rec1.Body.String())
	}

	// 5. El Dueño desactiva al usuario inmediatamente en la base de datos
	_, err = env.Pool.Exec(env.Ctx, "UPDATE users SET is_active = false WHERE id = $1", userID)
	if err != nil {
		t.Fatalf("error desactivando usuario en bd: %v", err)
	}

	// 6. En la siguiente petición (<1 ms después), con el token JWT AÚN VIGENTE, falla inmediatamente con 401
	req2 := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	env.Router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 para usuario desactivado inmediatamente, obtuvo %d: %s", rec2.Code, rec2.Body.String())
	}
}
