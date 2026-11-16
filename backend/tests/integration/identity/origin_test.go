package identity_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"maderera/backend/tests/integration/testhelper"
)

func TestAuth_OriginHeader_VerifiedOnRefreshAndLogout(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	body, _ := json.Marshal(map[string]string{"refresh_token": "token_cualquiera"})

	// 1. Refresh con Origin no autorizado (ej. atacante externo) -> 403 Forbidden (invalid_origin)
	reqBadOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(body))
	reqBadOrigin.Header.Set("Content-Type", "application/json")
	reqBadOrigin.Header.Set("Origin", "http://sitio-malicioso-atacante.com")
	recBadOrigin := httptest.NewRecorder()
	env.Router.ServeHTTP(recBadOrigin, reqBadOrigin)

	if recBadOrigin.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden para Origin no permitido en refresh, obtuvo %d: %s", recBadOrigin.Code, recBadOrigin.Body.String())
	}

	var errPayload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(recBadOrigin.Body).Decode(&errPayload)
	if errPayload.Error.Code != "invalid_origin" {
		t.Errorf("esperaba error code 'invalid_origin', obtuvo '%s'", errPayload.Error.Code)
	}

	// 2. Refresh con Origin ausente -> 403 Forbidden (invalid_origin)
	reqMissingOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(body))
	reqMissingOrigin.Header.Set("Content-Type", "application/json")
	recMissingOrigin := httptest.NewRecorder()
	env.Router.ServeHTTP(recMissingOrigin, reqMissingOrigin)

	if recMissingOrigin.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden para Origin ausente en refresh, obtuvo %d: %s", recMissingOrigin.Code, recMissingOrigin.Body.String())
	}

	// 3. Logout con Origin no autorizado -> 403 Forbidden (invalid_origin)
	reqLogoutBad := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqLogoutBad.Header.Set("Origin", "http://sitio-malicioso-atacante.com")
	recLogoutBad := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogoutBad, reqLogoutBad)

	if recLogoutBad.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden para Origin no permitido en logout, obtuvo %d: %s", recLogoutBad.Code, recLogoutBad.Body.String())
	}

	// 4. Logout con Origin ausente -> 403 Forbidden (invalid_origin)
	reqLogoutMissing := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	recLogoutMissing := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogoutMissing, reqLogoutMissing)

	if recLogoutMissing.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden para Origin ausente en logout, obtuvo %d: %s", recLogoutMissing.Code, recLogoutMissing.Body.String())
	}

	// 5. Host propio pero no configurado en ALLOWED_ORIGINS -> 403 Forbidden
	env.Config.AllowedOrigins = []string{"http://localhost:4200"}
	reqHostOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqHostOrigin.Host = "127.0.0.1:8080"
	reqHostOrigin.Header.Set("Origin", "http://127.0.0.1:8080")
	recHostOrigin := httptest.NewRecorder()
	env.Router.ServeHTTP(recHostOrigin, reqHostOrigin)

	if recHostOrigin.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 para host propio no listado en ALLOWED_ORIGINS, obtuvo %d: %s", recHostOrigin.Code, recHostOrigin.Body.String())
	}

	// 6. Logout con Origin permitido -> 200 OK
	reqLogoutGood := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqLogoutGood.Header.Set("Origin", "http://localhost:4200")
	recLogoutGood := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogoutGood, reqLogoutGood)

	if recLogoutGood.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK para Origin permitido en logout, obtuvo %d: %s", recLogoutGood.Code, recLogoutGood.Body.String())
	}
}
