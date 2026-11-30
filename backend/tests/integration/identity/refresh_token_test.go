package identity_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/usecases"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestAuth_RefreshToken_ReuseDetection_RevokesFamily(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID := uuid.New()
	hash, _ := auth.HashPassword("ClaveSegura2026!")
	user := &domain.User{
		ID:                 userID,
		Email:              "refresh.test@madererasjt.pe",
		FullName:           "Usuario Refresh",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)

	// Crear refresh token inicial en familia F1
	rawToken1, tokenHash1, _ := usecases.GenerateSecureToken(32)
	familyID := uuid.New()
	token1 := &domain.RefreshToken{
		FamilyID:  familyID,
		UserID:    userID,
		TokenHash: tokenHash1,
		IsUsed:    false,
		IsRevoked: false,
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	}
	_ = env.Identity.RefreshTokenRepo.Create(env.Ctx, token1)

	// 1. Primera rotación (normal)
	refreshBody1, _ := json.Marshal(map[string]string{"refresh_token": rawToken1})
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(refreshBody1))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Origin", "http://localhost:4200")
	rec1 := httptest.NewRecorder()
	env.Router.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("primera rotacion esperaba 200, obtuvo %d: %s", rec1.Code, rec1.Body.String())
	}

	var refreshRes struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID                 string   `json:"id"`
			Email              string   `json:"email"`
			FullName           string   `json:"full_name"`
			Role               string   `json:"role"`
			MustChangePassword bool     `json:"must_change_password"`
			Warehouses         []string `json:"warehouses"`
		} `json:"user"`
	}
	if err := json.NewDecoder(bytes.NewReader(rec1.Body.Bytes())).Decode(&refreshRes); err != nil {
		t.Fatalf("error decodificando refresh response: %v", err)
	}
	if refreshRes.AccessToken == "" {
		t.Fatalf("refresh debio retornar access_token")
	}
	if refreshRes.User.ID != userID.String() || refreshRes.User.Email != user.Email || refreshRes.User.Role != user.RoleID {
		t.Fatalf("refresh debio retornar usuario restaurable, obtuvo %+v", refreshRes.User)
	}
	if refreshRes.User.MustChangePassword != user.MustChangePassword {
		t.Fatalf("refresh debio preservar must_change_password")
	}
	if refreshRes.User.Warehouses == nil {
		t.Fatalf("refresh debio retornar warehouses como arreglo (puede ser vacio)")
	}

	var rawToken2 string
	for _, c := range rec1.Result().Cookies() {
		if c.Name == "refresh_token" {
			rawToken2 = c.Value
			break
		}
	}
	if rawToken2 == "" {
		t.Fatalf("no se obtuvo nuevo refresh token en cookie")
	}

	// 2. Reintento con rawToken1 DENTRO de la ventana de gracia (10s) -> Debe tener éxito (Adjustment 2)
	reqRetry := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(refreshBody1))
	reqRetry.Header.Set("Content-Type", "application/json")
	reqRetry.Header.Set("Origin", "http://localhost:4200")
	recRetry := httptest.NewRecorder()
	env.Router.ServeHTTP(recRetry, reqRetry)

	if recRetry.Code != http.StatusOK {
		t.Fatalf("reintento dentro de la ventana de gracia debio ser 200, obtuvo %d: %s", recRetry.Code, recRetry.Body.String())
	}
	var retryRes struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.NewDecoder(bytes.NewReader(recRetry.Body.Bytes())).Decode(&retryRes)
	if retryRes.AccessToken == "" || retryRes.User.ID != userID.String() {
		t.Fatalf("reintento en ventana de gracia debio retornar access_token y user, obtuvo %+v", retryRes)
	}

	// 3. Simular expiración de ventana de gracia retrocediendo used_at en la base de datos
	_, err := env.Pool.Exec(env.Ctx,
		"UPDATE refresh_tokens SET used_at = now() - interval '30 seconds' WHERE token_hash = $1",
		tokenHash1,
	)
	if err != nil {
		t.Fatalf("error retrocediendo used_at: %v", err)
	}

	// 4. Intento de reutilización fuera de la ventana de gracia -> Debe detectar ataque, revocar familia y retornar 401
	reqAttack := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(refreshBody1))
	reqAttack.Header.Set("Content-Type", "application/json")
	reqAttack.Header.Set("Origin", "http://localhost:4200")
	recAttack := httptest.NewRecorder()
	env.Router.ServeHTTP(recAttack, reqAttack)

	if recAttack.Code != http.StatusUnauthorized {
		t.Fatalf("reutilizacion fuera de ventana de gracia debio retornar 401, obtuvo %d: %s", recAttack.Code, recAttack.Body.String())
	}

	var errPayload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(recAttack.Body).Decode(&errPayload)
	if errPayload.Error.Code != "token_reused" {
		t.Errorf("esperaba error code 'token_reused', obtuvo '%s'", errPayload.Error.Code)
	}

	// 5. Verificar que el token legítimo posterior (rawToken2) también fue revocado automáticamente
	refreshBody2, _ := json.Marshal(map[string]string{"refresh_token": rawToken2})
	reqToken2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(refreshBody2))
	reqToken2.Header.Set("Content-Type", "application/json")
	reqToken2.Header.Set("Origin", "http://localhost:4200")
	recToken2 := httptest.NewRecorder()
	env.Router.ServeHTTP(recToken2, reqToken2)

	if recToken2.Code != http.StatusUnauthorized {
		t.Fatalf("toda la familia debio estar revocada, pero token2 obtuvo %d: %s", recToken2.Code, recToken2.Body.String())
	}
}

func TestAuth_RefreshToken_ConcurrentRefreshes_SafeWithRowLock(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID := uuid.New()
	hash, _ := auth.HashPassword("ClaveSegura2026!")
	user := &domain.User{
		ID:                 userID,
		Email:              "concurrent.refresh@madererasjt.pe",
		FullName:           "Usuario Concurrente",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)

	rawToken, tokenHash, _ := usecases.GenerateSecureToken(32)
	familyID := uuid.New()
	_ = env.Identity.RefreshTokenRepo.Create(env.Ctx, &domain.RefreshToken{
		FamilyID:  familyID,
		UserID:    userID,
		TokenHash: tokenHash,
		IsUsed:    false,
		IsRevoked: false,
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	})

	// Disparo simultáneo de 2 peticiones con el mismo token
	var wg sync.WaitGroup
	codes := make([]int, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			body, _ := json.Marshal(map[string]string{"refresh_token": rawToken})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "http://localhost:4200")
			rec := httptest.NewRecorder()
			env.Router.ServeHTTP(rec, req)
			codes[idx] = rec.Code
		}(i)
	}

	wg.Wait()

	// Ambos hilos deben haber obtenido 200 (uno rota el token y el otro se beneficia de la ventana de gracia)
	for i, code := range codes {
		if code != http.StatusOK {
			t.Errorf("worker %d fallo con codigo %d", i, code)
		}
	}
}

func TestAuth_RefreshToken_RetryWithinGracePeriod_ReturnsActiveToken(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID := uuid.New()
	hash, _ := auth.HashPassword("ClaveSegura2026!")
	user := &domain.User{
		ID:                 userID,
		Email:              "retry.grace@madererasjt.pe",
		FullName:           "Usuario Reintento",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)

	rawToken, tokenHash, _ := usecases.GenerateSecureToken(32)
	familyID := uuid.New()
	_ = env.Identity.RefreshTokenRepo.Create(env.Ctx, &domain.RefreshToken{
		FamilyID:  familyID,
		UserID:    userID,
		TokenHash: tokenHash,
		IsUsed:    false,
		IsRevoked: false,
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	})

	body, _ := json.Marshal(map[string]string{"refresh_token": rawToken})

	// 1. Primer intento: rota el token
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(body))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Origin", "http://localhost:4200")
	rec1 := httptest.NewRecorder()
	env.Router.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("primer refresh debio responder 200, obtuvo %d", rec1.Code)
	}

	var res1 struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.NewDecoder(rec1.Body).Decode(&res1)
	if res1.AccessToken == "" || res1.User.ID != userID.String() {
		t.Fatalf("se esperaba access token y user en primera rotacion, obtuvo %+v", res1)
	}

	// 2. Reintento inmediato (misma petición con rawToken dentro de la ventana de gracia de 10s)
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Origin", "http://localhost:4200")
	rec2 := httptest.NewRecorder()
	env.Router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("reintento dentro de la ventana de gracia debio responder 200 OK, obtuvo %d: %s", rec2.Code, rec2.Body.String())
	}

	var res2 struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.NewDecoder(rec2.Body).Decode(&res2)
	if res2.AccessToken == "" || res2.User.ID != userID.String() {
		t.Fatalf("se esperaba access token y user en reintento dentro de ventana de gracia, obtuvo %+v", res2)
	}
}

func TestAuth_RefreshToken_RestoresSessionAndWarehouses_ForAllRoles(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes activas: %v", err)
	}
	whID := warehouses[0].ID

	roles := []string{"dueño", "administrativo", "ventas", "encargado_almacen"}
	pass := "ClaveSegura2026!"
	hash, err := auth.HashPassword(pass)
	if err != nil {
		t.Fatalf("error hasheando password: %v", err)
	}

	for _, role := range roles {
		t.Run("rol_"+role, func(t *testing.T) {
			userID := uuid.New()
			user := &domain.User{
				ID:                 userID,
				Email:              fmt.Sprintf("refresh.%s@madererasjt.pe", role),
				FullName:           "Usuario " + role,
				PasswordHash:       hash,
				RoleID:             role,
				IsActive:           true,
				MustChangePassword: false,
				TokenVersion:       1,
			}
			if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
				t.Fatalf("error creando usuario %s: %v", role, err)
			}

			var expectedWarehouses []string
			if role != "dueño" {
				if err := env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{whID}); err != nil {
					t.Fatalf("error asignando sede a %s: %v", role, err)
				}
				expectedWarehouses = []string{whID.String()}
			} else {
				expectedWarehouses = []string{}
			}

			loginBody, _ := json.Marshal(map[string]string{
				"email":    user.Email,
				"password": pass,
			})
			reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
			reqLogin.Header.Set("Content-Type", "application/json")
			recLogin := httptest.NewRecorder()
			env.Router.ServeHTTP(recLogin, reqLogin)
			if recLogin.Code != http.StatusOK {
				t.Fatalf("login fallido para %s: %d %s", role, recLogin.Code, recLogin.Body.String())
			}

			var refreshCookie *http.Cookie
			for _, c := range recLogin.Result().Cookies() {
				if c.Name == "refresh_token" {
					refreshCookie = c
					break
				}
			}
			if refreshCookie == nil || refreshCookie.Value == "" {
				t.Fatalf("login de %s no emitio cookie refresh_token", role)
			}

			reqRefresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
			reqRefresh.AddCookie(refreshCookie)
			reqRefresh.Header.Set("Origin", "http://localhost:4200")
			recRefresh := httptest.NewRecorder()
			env.Router.ServeHTTP(recRefresh, reqRefresh)
			if recRefresh.Code != http.StatusOK {
				t.Fatalf("refresh fallido para %s: %d %s", role, recRefresh.Code, recRefresh.Body.String())
			}

			var refreshRes struct {
				AccessToken string `json:"access_token"`
				User        struct {
					ID                 string   `json:"id"`
					Email              string   `json:"email"`
					Role               string   `json:"role"`
					MustChangePassword bool     `json:"must_change_password"`
					Warehouses         []string `json:"warehouses"`
				} `json:"user"`
			}
			if err := json.NewDecoder(recRefresh.Body).Decode(&refreshRes); err != nil {
				t.Fatalf("error decodificando refresh response para %s: %v", role, err)
			}
			if refreshRes.AccessToken == "" {
				t.Fatalf("access_token vacio tras refresh para %s", role)
			}
			if refreshRes.User.ID != userID.String() || refreshRes.User.Role != role || refreshRes.User.MustChangePassword {
				t.Fatalf("usuario restaurado inesperado para %s: %+v", role, refreshRes.User)
			}
			if len(refreshRes.User.Warehouses) != len(expectedWarehouses) {
				t.Fatalf("warehouses inesperados para %s: obtuvo %v, esperaba %v", role, refreshRes.User.Warehouses, expectedWarehouses)
			}
			if len(expectedWarehouses) == 1 && refreshRes.User.Warehouses[0] != expectedWarehouses[0] {
				t.Fatalf("warehouse UUID inesperado para %s: obtuvo %s, esperaba %s", role, refreshRes.User.Warehouses[0], expectedWarehouses[0])
			}
		})
	}
}
