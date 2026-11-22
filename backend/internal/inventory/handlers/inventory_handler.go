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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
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
	completeCostUC         *usecases.CompleteMovementLineCostUseCase
	getPendingCostsUC      *usecases.GetPendingCostsUseCase
	getOpeningPendingCostsUC *usecases.GetOpeningPendingCostsUseCase
	getUnregularizedStockUC *usecases.GetUnregularizedStockUseCase
	dispatchTransferUC     *usecases.DispatchTransferUseCase
	receiveTransferUC      *usecases.ReceiveTransferUseCase
	cancelTransferUC       *usecases.CancelTransferUseCase
	getTransferUC          *usecases.GetTransferUseCase
	listTransfersUC        *usecases.ListTransfersUseCase
	cutUC                  *usecases.CutUseCase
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
	completeCostUC *usecases.CompleteMovementLineCostUseCase,
	getPendingCostsUC *usecases.GetPendingCostsUseCase,
	getOpeningPendingCostsUC *usecases.GetOpeningPendingCostsUseCase,
	getUnregularizedStockUC *usecases.GetUnregularizedStockUseCase,
	dispatchTransferUC *usecases.DispatchTransferUseCase,
	receiveTransferUC *usecases.ReceiveTransferUseCase,
	cancelTransferUC *usecases.CancelTransferUseCase,
	getTransferUC *usecases.GetTransferUseCase,
	listTransfersUC *usecases.ListTransfersUseCase,
	cutUC *usecases.CutUseCase,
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
		completeCostUC:         completeCostUC,
		getPendingCostsUC:      getPendingCostsUC,
		getOpeningPendingCostsUC: getOpeningPendingCostsUC,
		getUnregularizedStockUC: getUnregularizedStockUC,
		dispatchTransferUC:     dispatchTransferUC,
		receiveTransferUC:      receiveTransferUC,
		cancelTransferUC:       cancelTransferUC,
		getTransferUC:          getTransferUC,
		listTransfersUC:        listTransfersUC,
		cutUC:                  cutUC,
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
			UnitCost:  l.UnitCost,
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

// CompleteMovementLineCost permite a Dueño y Administrativo registrar el costo unitario de una línea de ingreso.
func (h *InventoryHandler) CompleteMovementLineCost(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	lineIDStr := chi.URLParam(r, "line_id")
	lineID, err := uuid.Parse(lineIDStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "identificador de línea inválido"))
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo cuerpo de petición"))
		return
	}

	var req CompleteCostRequest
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

	res, err := h.completeCostUC.Execute(r.Context(), usecases.CompleteMovementLineCostInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		LineID:            lineID,
		UnitCost:          req.UnitCost,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
		IPAddress:         r.RemoteAddr,
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	if res.Replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, http.StatusOK, CompleteCostResponse{
		LineID:    res.LineID,
		UnitCost:  res.UnitCost,
		CreatedAt: res.CreatedAt,
	})
}

// GetPendingCosts devuelve la lista paginada por cursor de líneas de ingreso pendientes de costear.
func (h *InventoryHandler) GetPendingCosts(w http.ResponseWriter, r *http.Request) {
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
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido"))
			return
		}
		warehouseID = &parsed
	}

	var cursorSeq int64
	if cursorParam := strings.TrimSpace(r.URL.Query().Get("cursor")); cursorParam != "" {
		val, err := strconv.ParseInt(cursorParam, 10, 64)
		if err != nil {
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cursor inválido"))
			return
		}
		cursorSeq = val
	}

	limit := 50
	if limStr := strings.TrimSpace(r.URL.Query().Get("limit")); limStr != "" {
		if val, err := strconv.Atoi(limStr); err == nil && val > 0 {
			limit = val
		}
	}

	res, err := h.getPendingCostsUC.Execute(r.Context(), usecases.GetPendingCostsInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
		CursorSeq:         cursorSeq,
		Limit:             limit,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	items := make([]PendingCostItemResponse, len(res.Items))
	for i, it := range res.Items {
		items[i] = PendingCostItemResponse{
			Seq:             it.Seq,
			LineID:          it.LineID,
			DocumentID:      it.DocumentID,
			WarehouseID:     it.WarehouseID,
			VariantID:       it.VariantID,
			ProductName:     it.ProductName,
			CanonicalKey:    it.CanonicalKey,
			Quantity:        it.Quantity,
			ReferenceText:   it.ReferenceText,
			Supplier:        it.Supplier,
			CreatedAt:       it.CreatedAt,
			CreatedByUserID: it.CreatedByUserID,
		}
	}

	response.JSON(w, http.StatusOK, ListPendingCostsResponse{
		Items:      items,
		NextCursor: res.NextCursor,
	})
}

// GetOpeningPendingCosts devuelve la lista de líneas de apertura sin costo (unit_cost IS NULL) dedicadas a Dueño y Administrativo.
func (h *InventoryHandler) GetOpeningPendingCosts(w http.ResponseWriter, r *http.Request) {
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
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido"))
			return
		}
		warehouseID = &parsed
	}

	var cursorSeq int64
	if cursorParam := strings.TrimSpace(r.URL.Query().Get("cursor")); cursorParam != "" {
		val, err := strconv.ParseInt(cursorParam, 10, 64)
		if err != nil {
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cursor inválido"))
			return
		}
		cursorSeq = val
	}

	limit := 50
	if limStr := strings.TrimSpace(r.URL.Query().Get("limit")); limStr != "" {
		if val, err := strconv.Atoi(limStr); err == nil && val > 0 {
			limit = val
		}
	}

	res, err := h.getOpeningPendingCostsUC.Execute(r.Context(), usecases.GetPendingCostsInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
		CursorSeq:         cursorSeq,
		Limit:             limit,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	items := make([]PendingCostItemResponse, len(res.Items))
	for i, it := range res.Items {
		items[i] = PendingCostItemResponse{
			Seq:             it.Seq,
			LineID:          it.LineID,
			DocumentID:      it.DocumentID,
			WarehouseID:     it.WarehouseID,
			VariantID:       it.VariantID,
			ProductName:     it.ProductName,
			CanonicalKey:    it.CanonicalKey,
			Quantity:        it.Quantity,
			ReferenceText:   it.ReferenceText,
			Supplier:        it.Supplier,
			CreatedAt:       it.CreatedAt,
			CreatedByUserID: it.CreatedByUserID,
		}
	}

	response.JSON(w, http.StatusOK, ListPendingCostsResponse{
		Items:      items,
		NextCursor: res.NextCursor,
	})
}

// GetUnregularizedStock devuelve la lista de partidas con saldo negativo que requieren regularización.
func (h *InventoryHandler) GetUnregularizedStock(w http.ResponseWriter, r *http.Request) {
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
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido"))
			return
		}
		warehouseID = &parsed
	}

	res, err := h.getUnregularizedStockUC.Execute(r.Context(), usecases.GetUnregularizedStockInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	items := make([]UnregularizedItemResponse, len(res.Items))
	for i, it := range res.Items {
		items[i] = UnregularizedItemResponse{
			WarehouseID:      it.WarehouseID,
			WarehouseName:    it.WarehouseName,
			VariantID:        it.VariantID,
			ProductName:      it.ProductName,
			CanonicalKey:     it.CanonicalKey,
			CurrentStock:     it.CurrentStock,
			LastExitDate:     it.LastExitDate,
			LastObservations: it.LastObservations,
		}
	}

	response.JSON(w, http.StatusOK, ListUnregularizedResponse{
		Items: items,
	})
}

// DispatchTransfer procesa el despacho de una transferencia entre sedes con bloqueo canónico.
// HTTP 201 Created para despachos nuevos, HTTP 200 OK para replays idempotentes.
func (h *InventoryHandler) DispatchTransfer(w http.ResponseWriter, r *http.Request) {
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

	var req DispatchTransferRequest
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

	lines := make([]usecases.DispatchTransferLineInput, len(req.Lines))
	for i, l := range req.Lines {
		lines[i] = usecases.DispatchTransferLineInput{
			VariantID: l.VariantID,
			Quantity:  l.Quantity,
		}
	}

	res, err := h.dispatchTransferUC.Execute(r.Context(), usecases.DispatchTransferInput{
		ActorID:                actor.UserID,
		ActorRole:              actor.Role,
		ActorWarehouseIDs:      actor.Warehouses,
		OriginWarehouseID:      req.OriginWarehouseID,
		DestinationWarehouseID: req.DestinationWarehouseID,
		Lines:                  lines,
		IdempotencyKey:         idempotencyKey,
		Endpoint:               r.URL.Path,
		RequestHash:            reqHash,
		IPAddress:              r.RemoteAddr,
		UserAgent:              r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	status := http.StatusCreated
	if res.Replayed {
		status = http.StatusOK
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, status, res)
}

// ReceiveTransfer procesa la recepción de mercadería de una transferencia en sede destino.
// HTTP 200 OK tanto para nueva recepción como para replays idempotentes.
func (h *InventoryHandler) ReceiveTransfer(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	transferIDStr := chi.URLParam(r, "id")
	transferID, err := uuid.Parse(transferIDStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "id de transferencia inválido"))
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "error leyendo cuerpo de petición"))
		return
	}

	var req ReceiveTransferRequest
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

	lines := make([]usecases.ReceiveTransferLineInput, len(req.Lines))
	for i, l := range req.Lines {
		var vID uuid.UUID
		if l.VariantID != nil {
			vID = *l.VariantID
		}
		lines[i] = usecases.ReceiveTransferLineInput{
			TransferLineID:        l.TransferLineID,
			VariantID:             vID,
			QuantityReceived:      l.QuantityReceived,
			DifferenceReason:      l.DifferenceReason,
			DifferenceObservation: l.DifferenceObservation,
		}
	}

	res, err := h.receiveTransferUC.Execute(r.Context(), usecases.ReceiveTransferInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		TransferID:        transferID,
		Lines:             lines,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
		IPAddress:         r.RemoteAddr,
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	if res.Replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, http.StatusOK, res)
}

// CancelTransfer procesa la anulación de una transferencia despachada y revierte el stock en origen.
func (h *InventoryHandler) CancelTransfer(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	transferIDStr := chi.URLParam(r, "id")
	transferID, err := uuid.Parse(transferIDStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "id de transferencia inválido"))
		return
	}

	bodyBytes, _ := io.ReadAll(r.Body)
	var req CancelTransferRequest
	if len(bodyBytes) > 0 {
		_ = json.Unmarshal(bodyBytes, &req)
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "cabecera Idempotency-Key es obligatoria"))
		return
	}
	hash := sha256.Sum256(bodyBytes)
	reqHash := hex.EncodeToString(hash[:])

	res, err := h.cancelTransferUC.Execute(r.Context(), usecases.CancelTransferInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		TransferID:        transferID,
		Observations:      req.Observations,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
		IPAddress:         r.RemoteAddr,
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	if res.Replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, http.StatusOK, res)
}

// GetTransfer consulta el detalle de una transferencia con ocultamiento estricto de costos según rol.
func (h *InventoryHandler) GetTransfer(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	transferIDStr := chi.URLParam(r, "id")
	transferID, err := uuid.Parse(transferIDStr)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "id de transferencia inválido"))
		return
	}

	res, err := h.getTransferUC.Execute(r.Context(), actor.Role, actor.Warehouses, transferID)
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, res)
}

// ListTransfers lista transferencias filtradas opcionalmente por sede y estado.
func (h *InventoryHandler) ListTransfers(w http.ResponseWriter, r *http.Request) {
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
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido"))
			return
		}
		warehouseID = &parsed
	}

	var status *domain.TransferStatus
	statusParam := strings.TrimSpace(r.URL.Query().Get("status"))
	if statusParam != "" {
		st := domain.TransferStatus(statusParam)
		status = &st
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	res, err := h.listTransfersUC.Execute(r.Context(), actor.Role, actor.Warehouses, warehouseID, status, limit, offset)
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, res)
}

// RegisterCut procesa el corte atómico de una pieza en retazos más pequeños y merma opcional.
// HTTP 201 Created para registros nuevos, HTTP 200 OK para replays idempotentes.
func (h *InventoryHandler) RegisterCut(w http.ResponseWriter, r *http.Request) {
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

	var req RegisterCutRequest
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

	var origVariantID uuid.UUID
	if req.OriginalVariantID != nil && *req.OriginalVariantID != uuid.Nil {
		origVariantID = *req.OriginalVariantID
	} else if req.SourceVariantID != nil && *req.SourceVariantID != uuid.Nil {
		origVariantID = *req.SourceVariantID
	}

	rawPieces := req.Pieces
	if len(rawPieces) == 0 && len(req.Cuts) > 0 {
		rawPieces = req.Cuts
	}

	pieces := make([]usecases.CutPieceInput, len(rawPieces))
	for i, p := range rawPieces {
		pieces[i] = usecases.CutPieceInput{
			VariantID: p.VariantID,
			Quantity:  p.Quantity,
		}
	}

	var wasteReasonCode string
	if req.WasteReasonCode != nil {
		wasteReasonCode = *req.WasteReasonCode
	}

	res, err := h.cutUC.Execute(r.Context(), usecases.CutInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       req.WarehouseID,
		OriginalVariantID: origVariantID,
		Pieces:            pieces,
		WasteReasonID:     req.WasteReasonID,
		WasteReasonCode:   wasteReasonCode,
		WasteObservation:  req.WasteObservation,
		Observations:      req.Observations,
		IdempotencyKey:    idempotencyKey,
		Endpoint:          r.URL.Path,
		RequestHash:       reqHash,
		IPAddress:         r.RemoteAddr,
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	status := http.StatusCreated
	if res.Replayed {
		status = http.StatusOK
		w.Header().Set("X-Idempotent-Replay", "true")
	}

	response.JSON(w, status, CutResponse{
		DocumentID:  res.DocumentID,
		CutID:       res.CutID,
		WarehouseID: res.WarehouseID,
		HasWaste:    res.HasWaste,
		WasteAmount: res.WasteAmount,
		TotalPieces: res.TotalPieces,
		CreatedAt:   res.CreatedAt,
		IsReplay:    res.Replayed,
	})
}

