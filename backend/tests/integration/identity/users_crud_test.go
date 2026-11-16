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
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestUsers_LastOwnerProtection_Concurrent(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Crear dos dueños activos: Dueño A y Dueño B
	ownerAID := uuid.New()
	hashA, _ := auth.HashPassword("ClaveOwnerA2026!")
	ownerA := &domain.User{
		ID:                 ownerAID,
		Email:              "dueno.a@madererasjt.pe",
		FullName:           "Dueño A",
		PasswordHash:       hashA,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, ownerA)
	tokenA, _ := auth.GenerateAccessToken(ownerAID, ownerA.Email, "dueño", 1, env.Config.JWTSecret, 15*time.Minute)

	ownerBID := uuid.New()
	hashB, _ := auth.HashPassword("ClaveOwnerB2026!")
	ownerB := &domain.User{
		ID:                 ownerBID,
		Email:              "dueno.b@madererasjt.pe",
		FullName:           "Dueño B",
		PasswordHash:       hashB,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, ownerB)
	tokenB, _ := auth.GenerateAccessToken(ownerBID, ownerB.Email, "dueño", 1, env.Config.JWTSecret, 15*time.Minute)

	// 2. Concurrencia: Dueño A intenta desactivar a Dueño A y Dueño B intenta desactivar a Dueño B simultáneamente
	var wg sync.WaitGroup
	wg.Add(2)

	var codeA, codeB int

	go func() {
		defer wg.Done()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%s/deactivate", ownerAID), nil)
		req.Header.Set("Authorization", "Bearer "+tokenA)
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		codeA = rec.Code
	}()

	go func() {
		defer wg.Done()
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%s/deactivate", ownerBID), nil)
		req.Header.Set("Authorization", "Bearer "+tokenB)
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		codeB = rec.Code
	}()

	wg.Wait()

	// Exactamente uno debe tener éxito (200) y el otro debe fallar por conflicto (409) protegiendo al último dueño
	successCount := 0
	conflictCount := 0

	for _, code := range []int{codeA, codeB} {
		if code == http.StatusOK {
			successCount++
		} else if code == http.StatusConflict {
			conflictCount++
		}
	}

	if successCount != 1 || conflictCount != 1 {
		t.Fatalf("esperaba exactamente 1 éxito (200) y 1 conflicto (409), obtuvo codeA=%d, codeB=%d", codeA, codeB)
	}

	// 3. Verificar en base de datos que al menos 1 dueño activo permanece
	var activeOwnersCount int
	err := env.Pool.QueryRow(env.Ctx, "SELECT COUNT(*) FROM users WHERE role_id = 'dueño' AND is_active = true").Scan(&activeOwnersCount)
	if err != nil {
		t.Fatalf("error consultando conteo de dueños activos: %v", err)
	}

	if activeOwnersCount != 1 {
		t.Errorf("la regla del último dueño falló: quedaron %d dueños activos (esperaba exactamente 1)", activeOwnersCount)
	}

	// 4. Intento de cambiar el rol del último dueño a administrativo -> debe fallar con 409
	var remainingOwnerID uuid.UUID
	var remainingToken string
	if codeA == http.StatusConflict {
		remainingOwnerID = ownerAID
		remainingToken = tokenA
	} else {
		remainingOwnerID = ownerBID
		remainingToken = tokenB
	}

	patchBody, _ := json.Marshal(map[string]interface{}{
		"role_id": "administrativo",
	})
	patchReq := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/users/%s", remainingOwnerID), bytes.NewReader(patchBody))
	patchReq.Header.Set("Authorization", "Bearer "+remainingToken)
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	env.Router.ServeHTTP(patchRec, patchReq)

	if patchRec.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 al intentar cambiar el rol del último dueño activo, obtuvo %d: %s", patchRec.Code, patchRec.Body.String())
	}
}

func TestUsers_CreateAndResetPassword_TemporaryPasswordAndAudit(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	duenoID := uuid.New()
	hashDueno, _ := auth.HashPassword("ClaveDueno2026!")
	dueno := &domain.User{
		ID:                 duenoID,
		Email:              "dueno.crud@madererasjt.pe",
		FullName:           "Dueño Principal",
		PasswordHash:       hashDueno,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, dueno)
	tokenDueno, _ := auth.GenerateAccessToken(duenoID, dueno.Email, "dueño", 1, env.Config.JWTSecret, 15*time.Minute)

	// 1. Crear nuevo usuario (POST /api/v1/users)
	createBody, _ := json.Marshal(map[string]interface{}{
		"email":     "nuevo.vendedor@madererasjt.pe",
		"full_name": "Nuevo Vendedor Patio",
		"role_id":   "ventas",
	})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewReader(createBody))
	createReq.Header.Set("Authorization", "Bearer "+tokenDueno)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	env.Router.ServeHTTP(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("esperaba 201 Created al crear usuario, obtuvo %d: %s", createRec.Code, createRec.Body.String())
	}

	var createRes struct {
		User struct {
			ID                 uuid.UUID `json:"id"`
			Email              string    `json:"email"`
			RoleID             string    `json:"role_id"`
			MustChangePassword bool      `json:"must_change_password"`
		} `json:"user"`
		TemporaryPassword string `json:"temporary_password"`
	}
	if err := json.NewDecoder(createRec.Body).Decode(&createRes); err != nil {
		t.Fatalf("error decodificando respuesta de creacion: %v", err)
	}

	if createRes.TemporaryPassword == "" || len(createRes.TemporaryPassword) != 14 {
		t.Errorf("clave temporal inválida: %s", createRes.TemporaryPassword)
	}
	if !createRes.User.MustChangePassword {
		t.Errorf("nuevo usuario debe crearse con must_change_password=true")
	}

	// 2. Verificar que en audit_log NO existan password_hash ni temporary_password
	var newAuditData []byte
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT new_data
		FROM audit_log
		WHERE action = 'user.created' AND entity_id = $1
	`, createRes.User.ID.String()).Scan(&newAuditData)
	if err != nil {
		t.Fatalf("no se encontro registro user.created en audit_log: %v", err)
	}

	var auditMap map[string]interface{}
	_ = json.Unmarshal(newAuditData, &auditMap)

	if _, exists := auditMap["password_hash"]; exists {
		t.Errorf("FALLA CRÍTICA: password_hash fue guardado en audit_log")
	}
	if _, exists := auditMap["temporary_password"]; exists {
		t.Errorf("FALLA CRÍTICA: temporary_password fue guardado en audit_log")
	}

	// 3. Resetear contraseña (POST /api/v1/users/{id}/reset-password)
	resetReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%s/reset-password", createRes.User.ID), nil)
	resetReq.Header.Set("Authorization", "Bearer "+tokenDueno)
	resetRec := httptest.NewRecorder()
	env.Router.ServeHTTP(resetRec, resetReq)

	if resetRec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK en reset-password, obtuvo %d: %s", resetRec.Code, resetRec.Body.String())
	}

	var resetRes struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	_ = json.NewDecoder(resetRec.Body).Decode(&resetRes)

	if resetRes.TemporaryPassword == "" || len(resetRes.TemporaryPassword) != 14 {
		t.Errorf("clave temporal de reset inválida: %s", resetRes.TemporaryPassword)
	}

	// 4. Verificar auditoría del reset sin secretos
	var resetAuditData []byte
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT new_data
		FROM audit_log
		WHERE action = 'user.password_reset' AND entity_id = $1
	`, createRes.User.ID.String()).Scan(&resetAuditData)
	if err != nil {
		t.Fatalf("no se encontro registro user.password_reset en audit_log: %v", err)
	}

	var resetAuditMap map[string]interface{}
	_ = json.Unmarshal(resetAuditData, &resetAuditMap)
	if _, exists := resetAuditMap["password_hash"]; exists {
		t.Errorf("FALLA CRÍTICA: password_hash guardado en reset audit")
	}
	if _, exists := resetAuditMap["temporary_password"]; exists {
		t.Errorf("FALLA CRÍTICA: temporary_password guardado en reset audit")
	}
}

func TestUsers_Warehouses_ForbiddenForNonOwner(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	roles := []string{"administrativo", "ventas", "encargado_almacen"}

	targetUserID := uuid.New()
	targetWarehouseID := uuid.New()

	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/users"},
		{http.MethodPost, "/api/v1/users"},
		{http.MethodPatch, fmt.Sprintf("/api/v1/users/%s", targetUserID)},
		{http.MethodPost, fmt.Sprintf("/api/v1/users/%s/reset-password", targetUserID)},
		{http.MethodPost, fmt.Sprintf("/api/v1/users/%s/deactivate", targetUserID)},
		{http.MethodPost, fmt.Sprintf("/api/v1/users/%s/activate", targetUserID)},
		{http.MethodGet, "/api/v1/warehouses"},
		{http.MethodPost, "/api/v1/warehouses"},
		{http.MethodPatch, fmt.Sprintf("/api/v1/warehouses/%s", targetWarehouseID)},
	}

	for _, role := range roles {
		uID := uuid.New()
		token, _ := auth.GenerateAccessToken(uID, fmt.Sprintf("%s@madererasjt.pe", role), role, 1, env.Config.JWTSecret, 15*time.Minute)

		user := &domain.User{
			ID:                 uID,
			Email:              fmt.Sprintf("%s@madererasjt.pe", role),
			FullName:           "Usuario " + role,
			PasswordHash:       "hash",
			RoleID:             role,
			IsActive:           true,
			MustChangePassword: false,
			TokenVersion:       1,
		}
		_ = env.Identity.UserRepo.Create(env.Ctx, user)

		for _, ep := range endpoints {
			t.Run(fmt.Sprintf("%s_%s_%s", role, ep.method, ep.path), func(t *testing.T) {
				req := httptest.NewRequest(ep.method, ep.path, bytes.NewBufferString("{}"))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				env.Router.ServeHTTP(rec, req)

				if rec.Code != http.StatusForbidden {
					t.Errorf("esperaba 403 Forbidden para rol %s en %s %s, obtuvo %d: %s",
						role, ep.method, ep.path, rec.Code, rec.Body.String())
				}
			})
		}
	}
}

func TestWarehouse_Selector_MyWarehouses(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Obtener sedes sembradas
	warehouses, _ := env.Identity.WarehouseRepo.ListAll(env.Ctx)
	var paitaID, chiclayoID, talaraID uuid.UUID
	for _, w := range warehouses {
		if w.Code == "PAITA" {
			paitaID = w.ID
		} else if w.Code == "CHICLAYO" {
			chiclayoID = w.ID
		} else if w.Code == "TALARA" {
			talaraID = w.ID
		}
	}

	// Desactivar Talara para comprobar que no sale en my-warehouses
	_ = env.Identity.WarehouseRepo.Update(env.Ctx, talaraID, "Talara", "Calle Talara", false)

	// 2. Dueño consulta my-warehouses -> debe recibir solo sedes activas (Paita y Chiclayo)
	duenoID := uuid.New()
	duenoUser := &domain.User{
		ID:                 duenoID,
		Email:              "dueno.wh@madererasjt.pe",
		FullName:           "Dueño Sedes",
		PasswordHash:       "hash",
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, duenoUser)
	tokenDueno, _ := auth.GenerateAccessToken(duenoID, duenoUser.Email, "dueño", 1, env.Config.JWTSecret, 15*time.Minute)

	reqDueno := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/my-warehouses", nil)
	reqDueno.Header.Set("Authorization", "Bearer "+tokenDueno)
	recDueno := httptest.NewRecorder()
	env.Router.ServeHTTP(recDueno, reqDueno)

	if recDueno.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en my-warehouses para dueño, obtuvo %d", recDueno.Code)
	}

	var duenoList []domain.Warehouse
	_ = json.NewDecoder(recDueno.Body).Decode(&duenoList)

	if len(duenoList) != 2 {
		t.Errorf("dueño debió recibir 2 sedes activas, obtuvo %d", len(duenoList))
	}
	for _, w := range duenoList {
		if w.ID == talaraID {
			t.Errorf("sede inactiva Talara apareció en my-warehouses del dueño")
		}
	}

	// 3. Usuario Ventas asignado únicamente a Chiclayo -> debe recibir solo Chiclayo
	ventasID := uuid.New()
	ventasUser := &domain.User{
		ID:                 ventasID,
		Email:              "ventas.wh@madererasjt.pe",
		FullName:           "Ventas Chiclayo",
		PasswordHash:       "hash",
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, ventasUser)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, ventasID, []uuid.UUID{chiclayoID, talaraID})
	tokenVentas, _ := auth.GenerateAccessToken(ventasID, ventasUser.Email, "ventas", 1, env.Config.JWTSecret, 15*time.Minute)

	reqVentas := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/my-warehouses", nil)
	reqVentas.Header.Set("Authorization", "Bearer "+tokenVentas)
	recVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(recVentas, reqVentas)

	if recVentas.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en my-warehouses para ventas, obtuvo %d", recVentas.Code)
	}

	var ventasList []domain.Warehouse
	_ = json.NewDecoder(recVentas.Body).Decode(&ventasList)

	if len(ventasList) != 1 || ventasList[0].ID != chiclayoID {
		t.Errorf("ventas debió recibir únicamente Chiclayo (activa asignada), obtuvo: %+v", ventasList)
	}
	_ = paitaID
}

func TestUsers_Revocation_OnPasswordResetRoleOrWarehouseChange(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, _ := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	paitaID := warehouses[0].ID
	var chiclayoID uuid.UUID
	for _, w := range warehouses {
		if w.Code == "CHICLAYO" {
			chiclayoID = w.ID
			break
		}
	}

	// Token del dueño para ejecutar operaciones administrativas
	duenoID := uuid.New()
	dueno := &domain.User{
		ID:                 duenoID,
		Email:              "dueno.admin@madererasjt.pe",
		FullName:           "Dueño Admin",
		PasswordHash:       "hash",
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, dueno)
	tokenDueno, _ := auth.GenerateAccessToken(duenoID, dueno.Email, "dueño", 1, env.Config.JWTSecret, 15*time.Minute)

	// Crear usuario objeto de prueba
	userID := uuid.New()
	initialPass := "ClaveSegura2026!"
	initialHash, _ := auth.HashPassword(initialPass)
	targetUser := &domain.User{
		ID:                 userID,
		Email:              "target.empleado@madererasjt.pe",
		FullName:           "Empleado Trazabilidad",
		PasswordHash:       initialHash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, targetUser)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{paitaID})

	// Helper para hacer login y obtener access_token + refresh_token cookie
	loginUser := func(pwd string) (string, *http.Cookie) {
		loginBody, _ := json.Marshal(map[string]string{
			"email":    targetUser.Email,
			"password": pwd,
		})
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
		reqLogin.Header.Set("Content-Type", "application/json")
		recLogin := httptest.NewRecorder()
		env.Router.ServeHTTP(recLogin, reqLogin)

		if recLogin.Code != http.StatusOK {
			t.Fatalf("login falló con código %d: %s", recLogin.Code, recLogin.Body.String())
		}

		var loginRes struct {
			AccessToken string `json:"access_token"`
		}
		_ = json.NewDecoder(recLogin.Body).Decode(&loginRes)

		var refreshCookie *http.Cookie
		for _, c := range recLogin.Result().Cookies() {
			if c.Name == "refresh_token" {
				refreshCookie = c
				break
			}
		}
		return loginRes.AccessToken, refreshCookie
	}

	// 1. Caso A: Restablecer clave incrementa token_version y revoca refresh tokens
	tokenA, cookieA := loginUser(initialPass)
	if cookieA == nil {
		t.Fatalf("se esperaba cookie de refresh_token en login inicial")
	}

	// Restablecer clave como Dueño
	reqReset := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/users/%s/reset-password", userID), nil)
	reqReset.Header.Set("Authorization", "Bearer "+tokenDueno)
	recReset := httptest.NewRecorder()
	env.Router.ServeHTTP(recReset, reqReset)
	if recReset.Code != http.StatusOK {
		t.Fatalf("reset password falló con código %d: %s", recReset.Code, recReset.Body.String())
	}
	var resetRes struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	_ = json.NewDecoder(recReset.Body).Decode(&resetRes)

	// El token previo tokenA debe ser RECHAZADO de inmediato (401 unauthenticated) por token_version desactualizado
	reqCheckA := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/my-warehouses", nil)
	reqCheckA.Header.Set("Authorization", "Bearer "+tokenA)
	recCheckA := httptest.NewRecorder()
	env.Router.ServeHTTP(recCheckA, reqCheckA)
	if recCheckA.Code != http.StatusUnauthorized {
		t.Errorf("esperaba 401 unauthenticated tras reset de clave, obtuvo %d", recCheckA.Code)
	}

	// El refresh_token previo cookieA debe fallar en refresh por estar revocado
	reqRefreshA := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqRefreshA.Header.Set("Origin", "http://localhost:4200")
	reqRefreshA.AddCookie(cookieA)
	recRefreshA := httptest.NewRecorder()
	env.Router.ServeHTTP(recRefreshA, reqRefreshA)
	if recRefreshA.Code != http.StatusUnauthorized {
		t.Errorf("esperaba 401 al intentar refrescar con token revocado por reset de clave, obtuvo %d", recRefreshA.Code)
	}

	// Completar cambio obligatorio de clave tras reset
	loginTempToken, _ := loginUser(resetRes.TemporaryPassword)
	newPass := "NuevaClaveRobust2026!"
	changeBody, _ := json.Marshal(map[string]string{
		"current_password": resetRes.TemporaryPassword,
		"new_password":     newPass,
	})
	reqChange := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(changeBody))
	reqChange.Header.Set("Authorization", "Bearer "+loginTempToken)
	reqChange.Header.Set("Content-Type", "application/json")
	recChange := httptest.NewRecorder()
	env.Router.ServeHTTP(recChange, reqChange)
	if recChange.Code != http.StatusOK {
		t.Fatalf("cambio de clave tras reset falló con código %d: %s", recChange.Code, recChange.Body.String())
	}

	// 2. Caso B: Cambiar rol incrementa token_version y revoca refresh tokens
	tokenB, cookieB := loginUser(newPass)
	if cookieB == nil {
		t.Fatalf("se esperaba cookie de refresh_token en login B")
	}

	patchRoleBody, _ := json.Marshal(map[string]interface{}{
		"role_id": "administrativo",
	})
	reqPatchRole := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/users/%s", userID), bytes.NewReader(patchRoleBody))
	reqPatchRole.Header.Set("Authorization", "Bearer "+tokenDueno)
	reqPatchRole.Header.Set("Content-Type", "application/json")
	recPatchRole := httptest.NewRecorder()
	env.Router.ServeHTTP(recPatchRole, reqPatchRole)
	if recPatchRole.Code != http.StatusOK {
		t.Fatalf("cambio de rol falló con código %d: %s", recPatchRole.Code, recPatchRole.Body.String())
	}

	// El token previo tokenB debe ser RECHAZADO de inmediato (401 unauthenticated)
	reqCheckB := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/my-warehouses", nil)
	reqCheckB.Header.Set("Authorization", "Bearer "+tokenB)
	recCheckB := httptest.NewRecorder()
	env.Router.ServeHTTP(recCheckB, reqCheckB)
	if recCheckB.Code != http.StatusUnauthorized {
		t.Errorf("esperaba 401 unauthenticated tras cambio de rol, obtuvo %d", recCheckB.Code)
	}

	// El refresh_token previo cookieB debe estar revocado
	reqRefreshB := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqRefreshB.Header.Set("Origin", "http://localhost:4200")
	reqRefreshB.AddCookie(cookieB)
	recRefreshB := httptest.NewRecorder()
	env.Router.ServeHTTP(recRefreshB, reqRefreshB)
	if recRefreshB.Code != http.StatusUnauthorized {
		t.Errorf("esperaba 401 al refrescar con token revocado por cambio de rol, obtuvo %d", recRefreshB.Code)
	}

	// 3. Caso C: Cambiar sedes asignadas incrementa token_version y revoca refresh tokens
	tokenC, cookieC := loginUser(newPass)
	if cookieC == nil {
		t.Fatalf("se esperaba cookie de refresh_token en login C")
	}

	patchWhBody, _ := json.Marshal(map[string]interface{}{
		"warehouse_ids": []string{chiclayoID.String()},
	})
	reqPatchWh := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/users/%s", userID), bytes.NewReader(patchWhBody))
	reqPatchWh.Header.Set("Authorization", "Bearer "+tokenDueno)
	reqPatchWh.Header.Set("Content-Type", "application/json")
	recPatchWh := httptest.NewRecorder()
	env.Router.ServeHTTP(recPatchWh, reqPatchWh)
	if recPatchWh.Code != http.StatusOK {
		t.Fatalf("cambio de sedes falló con código %d: %s", recPatchWh.Code, recPatchWh.Body.String())
	}

	// El token previo tokenC debe ser RECHAZADO de inmediato (401 unauthenticated)
	reqCheckC := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/my-warehouses", nil)
	reqCheckC.Header.Set("Authorization", "Bearer "+tokenC)
	recCheckC := httptest.NewRecorder()
	env.Router.ServeHTTP(recCheckC, reqCheckC)
	if recCheckC.Code != http.StatusUnauthorized {
		t.Errorf("esperaba 401 unauthenticated tras cambio de sedes asignadas, obtuvo %d", recCheckC.Code)
	}

	// El refresh_token previo cookieC debe estar revocado
	reqRefreshC := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqRefreshC.Header.Set("Origin", "http://localhost:4200")
	reqRefreshC.AddCookie(cookieC)
	recRefreshC := httptest.NewRecorder()
	env.Router.ServeHTTP(recRefreshC, reqRefreshC)
	if recRefreshC.Code != http.StatusUnauthorized {
		t.Errorf("esperaba 401 al refrescar con token revocado por cambio de sedes, obtuvo %d", recRefreshC.Code)
	}
}
