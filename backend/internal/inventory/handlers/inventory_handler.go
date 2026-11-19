package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type InventoryHandler struct {
	ingressUC              *usecases.RegisterIngressUseCase
	exitUC                 *usecases.RegisterExitUseCase
	adjustUC               *usecases.RegisterAdjustmentUseCase
	reversalUC             *usecases.RegisterReversalUseCase
	reconcileJob           *usecases.ReconciliationJob
	getStockUC             *usecases.GetWarehouseStockUseCase
	getConsolidatedStockUC *usecases.GetConsolidatedStockUseCase
	getKardexUC            *usecases.GetKardexUseCase
	listAdjustmentsUC      *usecases.ListAdjustmentsUseCase
}

func NewInventoryHandler(
	ingressUC *usecases.RegisterIngressUseCase,
	exitUC *usecases.RegisterExitUseCase,
	adjustUC *usecases.RegisterAdjustmentUseCase,
	reversalUC *usecases.RegisterReversalUseCase,
	reconcileJob *usecases.ReconciliationJob,
	getStockUC *usecases.GetWarehouseStockUseCase,
	getConsolidatedStockUC *usecases.GetConsolidatedStockUseCase,
	getKardexUC *usecases.GetKardexUseCase,
	listAdjustmentsUC *usecases.ListAdjustmentsUseCase,
) *InventoryHandler {
	return &InventoryHandler{
		ingressUC:              ingressUC,
		exitUC:                 exitUC,
		adjustUC:               adjustUC,
		reversalUC:             reversalUC,
		reconcileJob:           reconcileJob,
		getStockUC:             getStockUC,
		getConsolidatedStockUC: getConsolidatedStockUC,
		getKardexUC:            getKardexUC,
		listAdjustmentsUC:      listAdjustmentsUC,
	}
}

// RegisterIngress procesa el registro de un nuevo ingreso de mercadería a una sede.
// HTTP 201 Created para registros nuevos, HTTP 200 OK para replays idempotentes.
func (h *InventoryHandler) RegisterIngress(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo cuerpo de petición"))
		return
	}

	var req RegisterIngressRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cuerpo de petición inválido"))
		return
	}

	if strings.TrimSpace(req.ReasonCode) == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de movimiento es obligatorio"))
		return
	}

	lines := make([]usecases.LineItemInput, len(req.Lines))
	for i, l := range req.Lines {
		lines[i] = usecases.LineItemInput{
			VariantID: l.VariantID,
			Quantity:  l.Quantity,
		}
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cabecera Idempotency-Key es obligatoria"))
		return
	}
	hash := sha256.Sum256(bodyBytes)
	reqHash := hex.EncodeToString(hash[:])

	res, err := h.ingressUC.Execute(r.Context(), usecases.RegisterIngressInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       req.WarehouseID,
		ReasonCode:        req.ReasonCode,
		Supplier:          req.Supplier,
		ReferenceText:     req.ReferenceText,
		Observations:      req.Observations,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
		Lines:             lines,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	status := http.StatusCreated
	if res.Replayed {
		if res.ResponseStatus != 0 {
			status = res.ResponseStatus
		}
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, status, MovementResponse{
		DocumentID:  res.DocumentID,
		WarehouseID: req.WarehouseID,
		Status:      "completed",
		CreatedAt:   res.CreatedAt,
		IsReplay:    res.Replayed,
	})
}

// RegisterExit procesa el registro de una salida de mercadería de una sede.
func (h *InventoryHandler) RegisterExit(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo cuerpo de petición"))
		return
	}

	var req RegisterExitRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cuerpo de petición inválido"))
		return
	}

	if strings.TrimSpace(req.ReasonCode) == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de movimiento es obligatorio"))
		return
	}

	lines := make([]usecases.LineItemInput, len(req.Lines))
	for i, l := range req.Lines {
		lines[i] = usecases.LineItemInput{
			VariantID: l.VariantID,
			Quantity:  l.Quantity,
		}
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cabecera Idempotency-Key es obligatoria"))
		return
	}
	hash := sha256.Sum256(bodyBytes)
	reqHash := hex.EncodeToString(hash[:])

	res, err := h.exitUC.Execute(r.Context(), usecases.RegisterExitInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       req.WarehouseID,
		ReasonCode:        req.ReasonCode,
		ReferenceText:     req.ReferenceText,
		Observations:      req.Observations,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
		Lines:             lines,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	status := http.StatusCreated
	if res.Replayed {
		if res.ResponseStatus != 0 {
			status = res.ResponseStatus
		}
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, status, MovementResponse{
		DocumentID:  res.DocumentID,
		WarehouseID: req.WarehouseID,
		Status:      "completed",
		CreatedAt:   res.CreatedAt,
		IsReplay:    res.Replayed,
	})
}

// RegisterAdjustment procesa el registro de un ajuste de inventario (positivo o negativo) con observación obligatoria.
func (h *InventoryHandler) RegisterAdjustment(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo cuerpo de petición"))
		return
	}

	var req RegisterAdjustmentRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cuerpo de petición inválido"))
		return
	}

	if strings.TrimSpace(req.ReasonCode) == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de movimiento es obligatorio"))
		return
	}

	lines := make([]usecases.AdjustmentLineInput, len(req.Lines))
	for i, l := range req.Lines {
		lines[i] = usecases.AdjustmentLineInput{
			VariantID:     l.VariantID,
			QuantityDelta: l.QuantityDelta,
		}
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cabecera Idempotency-Key es obligatoria"))
		return
	}
	hash := sha256.Sum256(bodyBytes)
	reqHash := hex.EncodeToString(hash[:])

	res, err := h.adjustUC.Execute(r.Context(), usecases.RegisterAdjustmentInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       req.WarehouseID,
		ReasonCode:        req.ReasonCode,
		ReferenceText:     req.ReferenceText,
		Observations:      req.Observations,
		Lines:             lines,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	status := http.StatusCreated
	if res.Replayed {
		if res.ResponseStatus != 0 {
			status = res.ResponseStatus
		}
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, status, MovementResponse{
		DocumentID:  res.DocumentID,
		WarehouseID: req.WarehouseID,
		Status:      "completed",
		CreatedAt:   res.CreatedAt,
		IsReplay:    res.Replayed,
	})
}

// RegisterReversal procesa la reversión de un documento completo de movimiento.
func (h *InventoryHandler) RegisterReversal(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo cuerpo de petición"))
		return
	}

	var req RegisterReversalRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cuerpo de petición inválido"))
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cabecera Idempotency-Key es obligatoria"))
		return
	}
	hash := sha256.Sum256(bodyBytes)
	reqHash := hex.EncodeToString(hash[:])

	res, err := h.reversalUC.Execute(r.Context(), usecases.RegisterReversalInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		DocumentID:        req.DocumentID,
		ReasonCode:        req.ReasonCode,
		Observations:      req.Observations,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	status := http.StatusCreated
	if res.Replayed {
		if res.ResponseStatus != 0 {
			status = res.ResponseStatus
		}
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, status, MovementResponse{
		DocumentID: res.DocumentID,
		Status:     "completed",
		CreatedAt:  res.CreatedAt,
		IsReplay:   res.Replayed,
	})
}

// RunReconciliation dispara la conciliación de saldos y alertas.
func (h *InventoryHandler) RunReconciliation(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rep, err := h.reconcileJob.Run(r.Context())
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, ReconciliationResponse{
		TotalDiscrepancies: rep.TotalDiscrepancies,
		AlertsEmitted:      rep.AlertsEmitted,
		Discrepancies:      rep.Discrepancies,
	})
}

// GetStock consulta los saldos de inventario de una sede específica.
func (h *InventoryHandler) GetStock(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawWarehouseID := r.URL.Query().Get("warehouse_id")
	warehouseID, err := uuid.Parse(rawWarehouseID)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido o ausente"))
		return
	}

	balances, err := h.getStockUC.Execute(r.Context(), usecases.GetWarehouseStockInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, balances)
}

// GetConsolidatedStock consulta el stock consolidado de variantes a través de las sedes.
func (h *InventoryHandler) GetConsolidatedStock(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	stock, err := h.getConsolidatedStockUC.Execute(r.Context(), usecases.GetConsolidatedStockInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, stock)
}

// GetKardex consulta el historial cronológico y secuencial de movimientos físicos por variante y sede.
func (h *InventoryHandler) GetKardex(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawWarehouseID := r.URL.Query().Get("warehouse_id")
	warehouseID, err := uuid.Parse(rawWarehouseID)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido o ausente"))
		return
	}

	rawVariantID := r.URL.Query().Get("variant_id")
	variantID, err := uuid.Parse(rawVariantID)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "variant_id inválido o ausente"))
		return
	}

	var startDate, endDate *time.Time
	if rawStart := r.URL.Query().Get("start_date"); rawStart != "" {
		if t, err := time.Parse(time.RFC3339, rawStart); err == nil {
			startDate = &t
		}
	}
	if rawEnd := r.URL.Query().Get("end_date"); rawEnd != "" {
		if t, err := time.Parse(time.RFC3339, rawEnd); err == nil {
			endDate = &t
		}
	}

	limit := 50
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		if l, err := strconv.Atoi(rawLimit); err == nil && l > 0 {
			limit = l
		}
	}
	if limit > 100 {
		limit = 100
	}

	offset := 0
	if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {
		if o, err := strconv.Atoi(rawOffset); err == nil && o >= 0 {
			offset = o
		}
	}

	var afterSeq *int64
	if rawAfterSeq := r.URL.Query().Get("after_seq"); rawAfterSeq != "" {
		if s, err := strconv.ParseInt(rawAfterSeq, 10, 64); err == nil && s >= 0 {
			afterSeq = &s
		}
	}

	entries, err := h.getKardexUC.Execute(r.Context(), usecases.GetKardexInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
		VariantID:         variantID,
		StartDate:         startDate,
		EndDate:           endDate,
		Limit:             limit,
		Offset:            offset,
		AfterSeq:          afterSeq,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, entries)
}

// ListAdjustments devuelve el historial de ajustes registrados para roles Dueño y Administrativo.
func (h *InventoryHandler) ListAdjustments(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	var warehouseID *uuid.UUID
	whParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))
	if whParam != "" {
		parsed, err := uuid.Parse(whParam)
		if err != nil {
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id invalido"))
			return
		}
		warehouseID = &parsed
	}

	limit := 50
	if limStr := r.URL.Query().Get("limit"); limStr != "" {
		if val, err := strconv.Atoi(limStr); err == nil && val > 0 {
			limit = val
		}
	}
	offset := 0
	if offStr := r.URL.Query().Get("offset"); offStr != "" {
		if val, err := strconv.Atoi(offStr); err == nil && val >= 0 {
			offset = val
		}
	}

	res, err := h.listAdjustmentsUC.Execute(r.Context(), usecases.ListAdjustmentsInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
		Limit:             limit,
		Offset:            offset,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, res)
}
