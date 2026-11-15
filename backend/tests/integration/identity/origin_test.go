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

	// 2. Logout con Origin no autorizado -> 403 Forbidden (invalid_origin)
	reqLogoutBad := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqLogoutBad.Header.Set("Origin", "http://sitio-malicioso-atacante.com")
	recLogoutBad := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogoutBad, reqLogoutBad)

	if recLogoutBad.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden para Origin no permitido en logout, obtuvo %d: %s", recLogoutBad.Code, recLogoutBad.Body.String())
	}

	// 3. Logout con Origin permitido -> 200 OK
	reqLogoutGood := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqLogoutGood.Header.Set("Origin", "http://localhost:4200")
	recLogoutGood := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogoutGood, reqLogoutGood)

	if recLogoutGood.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK para Origin permitido en logout, obtuvo %d: %s", recLogoutGood.Code, recLogoutGood.Body.String())
	}
}
