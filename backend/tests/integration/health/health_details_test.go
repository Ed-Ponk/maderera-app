package health_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestHealthEndpoint_AuthenticatedVsPublic(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Endpoint público GET /api/v1/health -> 200 OK sin autenticación
	reqPublic := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	recPublic := httptest.NewRecorder()
	env.Router.ServeHTTP(recPublic, reqPublic)

	if recPublic.Code != http.StatusOK {
		t.Fatalf("endpoint publico debio responder 200, obtuvo %d", recPublic.Code)
	}

	// 2. Endpoint detallado GET /api/v1/health/details sin sesión -> 401 Unauthorized
	reqDetailsNoAuth := httptest.NewRequest(http.MethodGet, "/api/v1/health/details", nil)
	recDetailsNoAuth := httptest.NewRecorder()
	env.Router.ServeHTTP(recDetailsNoAuth, reqDetailsNoAuth)

	if recDetailsNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("details sin sesion debio retornar 401, obtuvo %d", recDetailsNoAuth.Code)
	}

	// 3. Crear usuario rol Ventas
	ventasID := uuid.New()
	hashVentas, _ := auth.HashPassword("ClaveVentas2026!")
	ventasUser := &domain.User{
		ID:                 ventasID,
		Email:              "ventas.salud@madererasjt.pe",
		FullName:           "Vendedor Tienda",
		PasswordHash:       hashVentas,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, ventasUser)
	tokenVentas, _ := auth.GenerateAccessToken(ventasID, ventasUser.Email, "ventas", 1, env.Config.JWTSecret, 15*time.Minute)

	// GET /api/v1/health/details con rol Ventas -> 403 Forbidden (permission_denied) (Adjustment 10)
	reqDetailsVentas := httptest.NewRequest(http.MethodGet, "/api/v1/health/details", nil)
	reqDetailsVentas.Header.Set("Authorization", "Bearer "+tokenVentas)
	recDetailsVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(recDetailsVentas, reqDetailsVentas)

	if recDetailsVentas.Code != http.StatusForbidden {
		t.Fatalf("ventas debio recibir 403 en health/details, obtuvo %d", recDetailsVentas.Code)
	}

	// 4. Crear usuario rol Administrativo
	adminID := uuid.New()
	hashAdmin, _ := auth.HashPassword("ClaveAdmin2026!")
	adminUser := &domain.User{
		ID:                 adminID,
		Email:              "admin.salud@madererasjt.pe",
		FullName:           "Administrativo Salud",
		PasswordHash:       hashAdmin,
		RoleID:             "administrativo",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, adminUser)
	tokenAdmin, _ := auth.GenerateAccessToken(adminID, adminUser.Email, "administrativo", 1, env.Config.JWTSecret, 15*time.Minute)

	// GET /api/v1/health/details con rol Administrativo -> 200 OK con metricas
	reqDetailsAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/health/details", nil)
	reqDetailsAdmin.Header.Set("Authorization", "Bearer "+tokenAdmin)
	recDetailsAdmin := httptest.NewRecorder()
	env.Router.ServeHTTP(recDetailsAdmin, reqDetailsAdmin)

	if recDetailsAdmin.Code != http.StatusOK {
		t.Fatalf("administrativo debio recibir 200 en health/details, obtuvo %d: %s", recDetailsAdmin.Code, recDetailsAdmin.Body.String())
	}

	// 5. Crear usuario rol Dueño
	duenoID := uuid.New()
	hashDueno, _ := auth.HashPassword("ClaveDueno2026!")
	duenoUser := &domain.User{
		ID:                 duenoID,
		Email:              "dueno.salud@madererasjt.pe",
		FullName:           "Dueño Salud",
		PasswordHash:       hashDueno,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, duenoUser)
	tokenDueno, _ := auth.GenerateAccessToken(duenoID, duenoUser.Email, "dueño", 1, env.Config.JWTSecret, 15*time.Minute)

	// GET /api/v1/health/details con rol Dueño -> 200 OK con metricas
	reqDetailsDueno := httptest.NewRequest(http.MethodGet, "/api/v1/health/details", nil)
	reqDetailsDueno.Header.Set("Authorization", "Bearer "+tokenDueno)
	recDetailsDueno := httptest.NewRecorder()
	env.Router.ServeHTTP(recDetailsDueno, reqDetailsDueno)

	if recDetailsDueno.Code != http.StatusOK {
		t.Fatalf("dueno debio recibir 200 en health/details, obtuvo %d: %s", recDetailsDueno.Code, recDetailsDueno.Body.String())
	}

	var detailsRes struct {
		Status   string `json:"status"`
		Database struct {
			Status    string  `json:"status"`
			LatencyMs float64 `json:"latency_ms"`
		} `json:"database"`
		UptimeSeconds int64 `json:"uptime_seconds"`
	}
	if err := json.NewDecoder(recDetailsDueno.Body).Decode(&detailsRes); err != nil {
		t.Fatalf("error decodificando respuesta de details: %v", err)
	}

	if detailsRes.Status != "ok" || detailsRes.Database.Status != "connected" {
		t.Errorf("esperaba status=ok y database=connected, obtuvo: %+v", detailsRes)
	}
}
