package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/catalog/repositories"
	"maderera/backend/internal/catalog/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type CatalogHandler struct {
	repo                   repositories.CatalogRepository
	listVariantsUC         *usecases.ListVariantsUseCase
	getVariantByIDUC       *usecases.GetVariantByIDUseCase
	createVariantUC        *usecases.CreateVariantUseCase
	updateVariantUC        *usecases.UpdateVariantUseCase
	deactivateVariantUC    *usecases.DeactivateVariantUseCase
	activateVariantUC      *usecases.ActivateVariantUseCase
	setVariantPriceUC      *usecases.SetVariantPriceUseCase
	updateAttrDefUC        *usecases.UpdateAttributeDefinitionUseCase
	listProductsUC         *usecases.ListProductsUseCase
	createProductUC        *usecases.CreateProductUseCase
	updateProductUC        *usecases.UpdateProductUseCase
	deactivateProductUC    *usecases.DeactivateProductUseCase
	activateProductUC      *usecases.ActivateProductUseCase
	deactivateTypeUC       *usecases.DeactivateProductTypeUseCase
	trustedProxies         []string
}

func NewCatalogHandler(
	repo repositories.CatalogRepository,
	listVariantsUC *usecases.ListVariantsUseCase,
	getVariantByIDUC *usecases.GetVariantByIDUseCase,
	createVariantUC *usecases.CreateVariantUseCase,
	updateVariantUC *usecases.UpdateVariantUseCase,
	deactivateVariantUC *usecases.DeactivateVariantUseCase,
	activateVariantUC *usecases.ActivateVariantUseCase,
	setVariantPriceUC *usecases.SetVariantPriceUseCase,
	updateAttrDefUC *usecases.UpdateAttributeDefinitionUseCase,
	listProductsUC *usecases.ListProductsUseCase,
	createProductUC *usecases.CreateProductUseCase,
	updateProductUC *usecases.UpdateProductUseCase,
	deactivateProductUC *usecases.DeactivateProductUseCase,
	activateProductUC *usecases.ActivateProductUseCase,
	deactivateTypeUC *usecases.DeactivateProductTypeUseCase,
	trustedProxies []string,
) *CatalogHandler {
	return &CatalogHandler{
		repo:                repo,
		listVariantsUC:      listVariantsUC,
		getVariantByIDUC:    getVariantByIDUC,
		createVariantUC:     createVariantUC,
		updateVariantUC:     updateVariantUC,
		deactivateVariantUC: deactivateVariantUC,
		activateVariantUC:   activateVariantUC,
		setVariantPriceUC:   setVariantPriceUC,
		updateAttrDefUC:     updateAttrDefUC,
		listProductsUC:      listProductsUC,
		createProductUC:     createProductUC,
		updateProductUC:     updateProductUC,
		deactivateProductUC: deactivateProductUC,
		activateProductUC:   activateProductUC,
		deactivateTypeUC:    deactivateTypeUC,
		trustedProxies:      trustedProxies,
	}
}

// Product Types
func (h *CatalogHandler) ListProductTypes(w http.ResponseWriter, r *http.Request) {
	types, err := h.repo.ListProductTypes(r.Context())
	if err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, types)
}

func (h *CatalogHandler) DeactivateProductType(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}
	typeID := chi.URLParam(r, "id")
	ip := httpx.ExtractClientIP(r, h.trustedProxies)
	ua := r.UserAgent()

	if err := h.deactivateTypeUC.Execute(r.Context(), typeID, actor.UserID, actor.Role, ip, ua); err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "tipo de producto desactivado"})
}

// Attribute Definitions
func (h *CatalogHandler) ListAttributeDefinitions(w http.ResponseWriter, r *http.Request) {
	typeID := chi.URLParam(r, "id")
	defs, err := h.repo.ListAttributeDefinitions(r.Context(), typeID)
	if err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, defs)
}

type UpdateAttributeDefinitionRequest struct {
	Name         string   `json:"name"`
	Options      []string `json:"options"`
	IsRequired   bool     `json:"is_required"`
	DisplayOrder int      `json:"display_order"`
}

func (h *CatalogHandler) UpdateAttributeDefinition(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	typeID := chi.URLParam(r, "id")
	code := chi.URLParam(r, "code")

	var req UpdateAttributeDefinitionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	err := h.updateAttrDefUC.Execute(r.Context(), usecases.UpdateAttributeDefinitionInput{
		ProductTypeID: typeID,
		AttributeCode: code,
		Name:          req.Name,
		Options:       req.Options,
		IsRequired:    req.IsRequired,
		DisplayOrder:  req.DisplayOrder,
		ActorID:       actor.UserID,
		ActorRole:     actor.Role,
		IPAddress:     httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent:     r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "definición de atributo actualizada"})
}

// Products
func (h *CatalogHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	typeID := r.URL.Query().Get("product_type_id")
	prods, err := h.listProductsUC.Execute(r.Context(), typeID)
	if err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, prods)
}

type CreateProductRequest struct {
	ProductTypeID string `json:"product_type_id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Description   string `json:"description"`
}

func (h *CatalogHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	prod, err := h.createProductUC.Execute(r.Context(), usecases.CreateProductInput{
		ProductTypeID: req.ProductTypeID,
		Code:          req.Code,
		Name:          req.Name,
		Description:   req.Description,
		ActorID:       actor.UserID,
		ActorRole:     actor.Role,
		IPAddress:     httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent:     r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusCreated, prod)
}

type UpdateProductRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *CatalogHandler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	prodID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	var req UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	prod, err := h.updateProductUC.Execute(r.Context(), usecases.UpdateProductInput{
		ProductID:   prodID,
		Name:        req.Name,
		Description: req.Description,
		ActorID:     actor.UserID,
		ActorRole:   actor.Role,
		IPAddress:     httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent:     r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, prod)
}

func (h *CatalogHandler) DeactivateProduct(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	prodID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	ip := httpx.ExtractClientIP(r, h.trustedProxies)
	ua := r.UserAgent()

	if err := h.deactivateProductUC.Execute(r.Context(), prodID, actor.UserID, actor.Role, ip, ua); err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "producto desactivado"})
}

func (h *CatalogHandler) ActivateProduct(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	prodID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	ip := httpx.ExtractClientIP(r, h.trustedProxies)
	ua := r.UserAgent()

	if err := h.activateProductUC.Execute(r.Context(), prodID, actor.UserID, actor.Role, ip, ua); err != nil {
		response.Error(w, r, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"message": "producto reactivado"})
}

// Variants
func (h *CatalogHandler) ListVariants(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	typeID := r.URL.Query().Get("product_type_id")
	rawProdID := r.URL.Query().Get("product_id")
	var prodID *uuid.UUID
	if rawProdID != "" {
		parsed, err := uuid.Parse(rawProdID)
		if err == nil {
			prodID = &parsed
		}
	}
	activeOnly := r.URL.Query().Get("active_only") == "true"

	variants, err := h.listVariantsUC.Execute(r.Context(), usecases.ListVariantsInput{
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		ProductTypeID:     typeID,
		ProductID:         prodID,
		ActiveOnly:        activeOnly,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, variants)
}

func (h *CatalogHandler) GetVariantByID(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	variantID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	variant, err := h.getVariantByIDUC.Execute(r.Context(), usecases.GetVariantByIDInput{
		VariantID:         variantID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, variant)
}

type CreateVariantRequest struct {
	ProductID  uuid.UUID      `json:"product_id"`
	SKU        string         `json:"sku"`
	Attributes map[string]any `json:"attributes"`
}

func (h *CatalogHandler) CreateVariant(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	var req CreateVariantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	productID := req.ProductID
	if pathID := chi.URLParam(r, "id"); pathID != "" {
		parsed, err := uuid.Parse(pathID)
		if err != nil {
			response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
			return
		}
		productID = parsed
	}

	variant, err := h.createVariantUC.Execute(r.Context(), usecases.CreateVariantInput{
		ProductID:  productID,
		SKU:        req.SKU,
		Attributes: req.Attributes,
		ActorID:    actor.UserID,
		ActorRole:  actor.Role,
		IPAddress:  httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent:  r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusCreated, variant)
}

type UpdateVariantRequest struct {
	Attributes map[string]any `json:"attributes"`
}

func (h *CatalogHandler) UpdateVariant(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	variantID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	var req UpdateVariantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	variant, err := h.updateVariantUC.Execute(r.Context(), usecases.UpdateVariantInput{
		VariantID:  variantID,
		Attributes: req.Attributes,
		ActorID:    actor.UserID,
		ActorRole:  actor.Role,
		IPAddress:  httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent:  r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, variant)
}

func (h *CatalogHandler) DeactivateVariant(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	variantID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	err = h.deactivateVariantUC.Execute(r.Context(), usecases.DeactivateVariantInput{
		VariantID: variantID,
		ActorID:   actor.UserID,
		ActorRole: actor.Role,
		IPAddress: httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "variante desactivada"})
}

func (h *CatalogHandler) ActivateVariant(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	variantID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	err = h.activateVariantUC.Execute(r.Context(), usecases.ActivateVariantInput{
		VariantID: variantID,
		ActorID:   actor.UserID,
		ActorRole: actor.Role,
		IPAddress: httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "variante reactivada"})
}

// Prices
type SetPriceRequest struct {
	WarehouseID uuid.UUID `json:"warehouse_id"`
	Price       string    `json:"price"`
}

func (h *CatalogHandler) SetVariantPrice(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	rawID := chi.URLParam(r, "id")
	variantID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	var req SetPriceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	err = h.setVariantPriceUC.Execute(r.Context(), usecases.SetVariantPriceInput{
		VariantID:         variantID,
		WarehouseID:       req.WarehouseID,
		Price:             req.Price,
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		IPAddress:         httpx.ExtractClientIP(r, h.trustedProxies),
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"message": "precio actualizado exitosamente"})
}
