package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/platform/httpx/middleware"
)

func TestWarehouseScope_ContextResolution(t *testing.T) {
	warehouseA := uuid.New()
	warehouseB := uuid.New()
	unassignedWarehouse := uuid.New()

	tests := []struct {
		name         string
		actor        *middleware.Actor
		paramName    string
		url          string
		isURLParam   bool
		expectedCode int
		expectedErr  string
	}{
		{
			name: "usuario con sede asignada en URLParam pasa con 200",
			actor: &middleware.Actor{
				UserID:     uuid.New(),
				Email:      "ventas@madererasjt.pe",
				Role:       "ventas",
				Warehouses: []uuid.UUID{warehouseA, warehouseB},
			},
			paramName:    "id",
			url:          "/warehouses/" + warehouseA.String(),
			isURLParam:   true,
			expectedCode: http.StatusOK,
		},
		{
			name: "usuario sin sede asignada en URLParam es rechazado con 403 warehouse_out_of_scope",
			actor: &middleware.Actor{
				UserID:     uuid.New(),
				Email:      "ventas@madererasjt.pe",
				Role:       "ventas",
				Warehouses: []uuid.UUID{warehouseA},
			},
			paramName:    "id",
			url:          "/warehouses/" + unassignedWarehouse.String(),
			isURLParam:   true,
			expectedCode: http.StatusForbidden,
			expectedErr:  "warehouse_out_of_scope",
		},
		{
			name: "resolucion por query param para usuario asignado",
			actor: &middleware.Actor{
				UserID:     uuid.New(),
				Email:      "encargado@madererasjt.pe",
				Role:       "encargado_almacen",
				Warehouses: []uuid.UUID{warehouseB},
			},
			paramName:    "warehouse_id",
			url:          "/movements?warehouse_id=" + warehouseB.String(),
			isURLParam:   false,
			expectedCode: http.StatusOK,
		},
		{
			name: "dueño tiene alcance global incluso para sedes no asignadas expresamente",
			actor: &middleware.Actor{
				UserID:     uuid.New(),
				Email:      "dueno@madererasjt.pe",
				Role:       "dueño",
				Warehouses: []uuid.UUID{warehouseA},
			},
			paramName:    "id",
			url:          "/warehouses/" + unassignedWarehouse.String(),
			isURLParam:   true,
			expectedCode: http.StatusOK,
		},
		{
			name: "parametro de sede con UUID invalido retorna 400 invalid_input",
			actor: &middleware.Actor{
				UserID:     uuid.New(),
				Email:      "ventas@madererasjt.pe",
				Role:       "ventas",
				Warehouses: []uuid.UUID{warehouseA},
			},
			paramName:    "id",
			url:          "/warehouses/no-es-uuid",
			isURLParam:   true,
			expectedCode: http.StatusBadRequest,
			expectedErr:  "invalid_input",
		},
		{
			name:         "sin contexto de actor retorna 401 unauthenticated",
			actor:        nil,
			paramName:    "id",
			url:          "/warehouses/" + warehouseA.String(),
			isURLParam:   true,
			expectedCode: http.StatusUnauthorized,
			expectedErr:  "unauthenticated",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := chi.NewRouter()

			// Handler que solo responde 200 OK si el middleware da el paso
			successHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			})

			if tt.isURLParam {
				r.With(func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						if tt.actor != nil {
							ctx := context.WithValue(req.Context(), middleware.ActorContextKey, tt.actor)
							req = req.WithContext(ctx)
						}
						next.ServeHTTP(w, req)
					})
				}).With(middleware.RequireWarehouseScope(tt.paramName)).Get("/warehouses/{"+tt.paramName+"}", successHandler)
			} else {
				r.With(func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
						if tt.actor != nil {
							ctx := context.WithValue(req.Context(), middleware.ActorContextKey, tt.actor)
							req = req.WithContext(ctx)
						}
						next.ServeHTTP(w, req)
					})
				}).With(middleware.RequireWarehouseScope(tt.paramName)).Get("/movements", successHandler)
			}

			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tt.expectedCode {
				t.Fatalf("esperaba codigo %d, obtuvo %d: %s", tt.expectedCode, rec.Code, rec.Body.String())
			}

			if tt.expectedErr != "" {
				var errRes struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				_ = json.NewDecoder(rec.Body).Decode(&errRes)
				if errRes.Error.Code != tt.expectedErr {
					t.Errorf("esperaba error code '%s', obtuvo '%s'", tt.expectedErr, errRes.Error.Code)
				}
			}
		})
	}
}
