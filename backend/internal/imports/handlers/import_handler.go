package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/imports/domain"
	"maderera/backend/internal/imports/repositories"
	"maderera/backend/internal/imports/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type ImportHandler struct {
	batchRepo       repositories.BatchRepository
	validateUC      *usecases.ValidateImportUseCase
	confirmUC       *usecases.ConfirmImportUseCase
}

func NewImportHandler(
	batchRepo repositories.BatchRepository,
	validateUC *usecases.ValidateImportUseCase,
	confirmUC *usecases.ConfirmImportUseCase,
) *ImportHandler {
	return &ImportHandler{
		batchRepo:  batchRepo,
		validateUC: validateUC,
		confirmUC:  confirmUC,
	}
}

func (h *ImportHandler) UploadBatch(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	// Limitar tamaño de subida a 10MB
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "archivo excede el tamaño máximo permitido (10MB)"))
		return
	}

	whStr := strings.TrimSpace(r.FormValue("warehouse_id"))
	warehouseID, err := uuid.Parse(whStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido o faltante"))
		return
	}

	dateStr := strings.TrimSpace(r.FormValue("business_date"))
	var businessDate time.Time
	if dateStr != "" {
		parsedDate, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "business_date debe tener formato YYYY-MM-DD"))
			return
		}
		businessDate = parsedDate
	} else {
		businessDate = time.Now().UTC()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "campo 'file' es obligatorio en el formulario multipart"))
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo bytes del archivo subido"))
		return
	}

	res, err := h.validateUC.Execute(r.Context(), usecases.ValidateImportInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
		BusinessDate:      businessDate,
		FileName:          header.Filename,
		FileBytes:         fileBytes,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"data": res,
	})
}

func (h *ImportHandler) GetBatch(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	idStr := chi.URLParam(r, "id")
	batchID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "id de lote inválido"))
		return
	}

	batch, err := h.batchRepo.GetBatchByID(r.Context(), batchID)
	if err != nil {
		response.Error(w, r, err)
		return
	}

	// Control de alcance para Administrativo
	if actor.Role == "administrativo" {
		inScope := false
		for _, wID := range actor.Warehouses {
			if wID == batch.WarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			response.Error(w, r, apperrors.New(apperrors.CodeWarehouseOutOfScope))
			return
		}
	}

	summary, _ := h.batchRepo.GetBatchSummary(r.Context(), batch.ID)
	rows, _ := h.batchRepo.GetBatchRows(r.Context(), batch.ID)

	var errorsList []usecases.RowErrorDTO
	for _, row := range rows {
		if row.Status == domain.RowStatusError && row.ErrorMessage != nil {
			errorsList = append(errorsList, usecases.RowErrorDTO{
				RowNumber:    row.RowNumber,
				RawData:      row.RawData,
				ErrorCode:    "validation_error",
				ErrorMessage: *row.ErrorMessage,
			})
		}
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"batch_id":   batch.ID,
			"status":     batch.Status,
			"file_name":  batch.FileName,
			"total_rows": summary.TotalRows,
			"valid_rows": summary.ValidRows,
			"error_rows": summary.ErrorRows,
			"errors":     errorsList,
			"summary":    summary,
		},
	})
}

func (h *ImportHandler) ConfirmBatch(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	idStr := chi.URLParam(r, "id")
	batchID, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "id de lote inválido"))
		return
	}

	idempKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempKey == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cabecera Idempotency-Key es obligatoria para confirmar importación"))
		return
	}

	reqHash := sha256.Sum256([]byte(batchID.String()))
	reqHashHex := hex.EncodeToString(reqHash[:])

	res, err := h.confirmUC.Execute(r.Context(), usecases.ConfirmImportInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		BatchID:           batchID,
		IdempotencyKey:    idempKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHashHex,
		IPAddress:         r.RemoteAddr,
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"data": res,
	})
}

func (h *ImportHandler) DownloadTemplate(w http.ResponseWriter, r *http.Request) {
	templateBytes, err := domain.GenerateTemplate()
	if err != nil {
		response.Error(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=\"plantilla_apertura_inventario.xlsx\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(templateBytes)
}
