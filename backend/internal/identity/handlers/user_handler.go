package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type UserHandler struct {
	listUC       *usecases.ListUsersUseCase
	createUC     *usecases.CreateUserUseCase
	updateUC     *usecases.UpdateUserUseCase
	resetPwdUC   *usecases.ResetPasswordUseCase
	deactivateUC *usecases.DeactivateUserUseCase
	activateUC   *usecases.ActivateUserUseCase
}

func NewUserHandler(
	listUC *usecases.ListUsersUseCase,
	createUC *usecases.CreateUserUseCase,
	updateUC *usecases.UpdateUserUseCase,
	resetPwdUC *usecases.ResetPasswordUseCase,
	deactivateUC *usecases.DeactivateUserUseCase,
	activateUC *usecases.ActivateUserUseCase,
) *UserHandler {
	return &UserHandler{
		listUC:       listUC,
		createUC:     createUC,
		updateUC:     updateUC,
		resetPwdUC:   resetPwdUC,
		deactivateUC: deactivateUC,
		activateUC:   activateUC,
	}
}

type UserWarehouseItem struct {
	ID     uuid.UUID `json:"id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
	IsMain bool      `json:"is_main"`
}

type UserItemResponse struct {
	ID                 uuid.UUID           `json:"id"`
	Email              string              `json:"email"`
	FullName           string              `json:"full_name"`
	RoleID             string              `json:"role_id"`
	IsActive           bool                `json:"is_active"`
	MustChangePassword bool                `json:"must_change_password"`
	Warehouses         []UserWarehouseItem `json:"warehouses"`
	CreatedAt          string              `json:"created_at"`
}

func toUserItemResponse(u domain.UserWithWarehouses) UserItemResponse {
	var whItems []UserWarehouseItem
	for _, w := range u.Warehouses {
		whItems = append(whItems, UserWarehouseItem{
			ID:     w.ID,
			Code:   w.Code,
			Name:   w.Name,
			IsMain: w.IsMain,
		})
	}
	return UserItemResponse{
		ID:                 u.ID,
		Email:              u.Email,
		FullName:           u.FullName,
		RoleID:             u.RoleID,
		IsActive:           u.IsActive,
		MustChangePassword: u.MustChangePassword,
		Warehouses:         whItems,
		CreatedAt:          u.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.listUC.Execute(r.Context())
	if err != nil {
		response.Error(w, r, err)
		return
	}

	var res []UserItemResponse
	for _, u := range users {
		res = append(res, toUserItemResponse(u))
	}

	response.JSON(w, http.StatusOK, res)
}

type CreateUserRequest struct {
	Email        string      `json:"email"`
	FullName     string      `json:"full_name"`
	RoleID       string      `json:"role_id"`
	WarehouseIDs []uuid.UUID `json:"warehouse_ids"`
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	out, err := h.createUC.Execute(r.Context(), usecases.CreateUserInput{
		Email:        req.Email,
		FullName:     req.FullName,
		RoleID:       req.RoleID,
		WarehouseIDs: req.WarehouseIDs,
		ActorID:      actor.UserID,
		ActorRole:    actor.Role,
		ClientIP:     httpx.ExtractClientIP(r, nil),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"user": map[string]interface{}{
			"id":                   out.User.ID,
			"email":                out.User.Email,
			"full_name":            out.User.FullName,
			"role_id":              out.User.RoleID,
			"is_active":            out.User.IsActive,
			"must_change_password": out.User.MustChangePassword,
		},
		"temporary_password": out.TemporaryPassword,
	})
}

type UpdateUserRequest struct {
	FullName     *string     `json:"full_name"`
	RoleID       *string     `json:"role_id"`
	IsActive     *bool       `json:"is_active"`
	WarehouseIDs []uuid.UUID `json:"warehouse_ids"`
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	targetID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	var req UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	updated, err := h.updateUC.Execute(r.Context(), usecases.UpdateUserInput{
		TargetUserID: targetID,
		FullName:     req.FullName,
		RoleID:       req.RoleID,
		IsActive:     req.IsActive,
		WarehouseIDs: req.WarehouseIDs,
		ActorID:      actor.UserID,
		ActorRole:    actor.Role,
		ClientIP:     httpx.ExtractClientIP(r, nil),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"id":        updated.ID,
		"email":     updated.Email,
		"full_name": updated.FullName,
		"role_id":   updated.RoleID,
		"is_active": updated.IsActive,
	})
}

func (h *UserHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	targetID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	tempPassword, err := h.resetPwdUC.Execute(r.Context(), usecases.ResetPasswordInput{
		TargetUserID: targetID,
		ActorID:      actor.UserID,
		ActorRole:    actor.Role,
		ClientIP:     httpx.ExtractClientIP(r, nil),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"temporary_password": tempPassword,
	})
}

func (h *UserHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	targetID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	err = h.deactivateUC.Execute(r.Context(), usecases.DeactivateUserInput{
		TargetUserID: targetID,
		ActorID:      actor.UserID,
		ActorRole:    actor.Role,
		ClientIP:     httpx.ExtractClientIP(r, nil),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *UserHandler) Activate(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	targetID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	err = h.activateUC.Execute(r.Context(), usecases.ActivateUserInput{
		TargetUserID: targetID,
		ActorID:      actor.UserID,
		ActorRole:    actor.Role,
		ClientIP:     httpx.ExtractClientIP(r, nil),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
