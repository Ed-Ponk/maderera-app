package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog/domain"
	apperrors "maderera/backend/platform/errors"
)

type CatalogRepository interface {
	// Product Types
	ListProductTypes(ctx context.Context) ([]domain.ProductType, error)
	GetProductTypeByID(ctx context.Context, id string) (*domain.ProductType, error)
	DeactivateProductType(ctx context.Context, id string) error
	CountActiveProductsByType(ctx context.Context, typeID string) (int, error)

	// Attribute Definitions
	ListAttributeDefinitions(ctx context.Context, productTypeID string) ([]domain.AttributeDefinition, error)
	GetAttributeDefinition(ctx context.Context, productTypeID, attributeCode string) (*domain.AttributeDefinition, error)
	UpdateAttributeDefinition(ctx context.Context, def *domain.AttributeDefinition) error
	CountVariantsUsingEnumOption(ctx context.Context, productTypeID, attributeCode, option string) (int, error)

	// Products
	ListProducts(ctx context.Context, productTypeID string) ([]domain.Product, error)
	GetProductByID(ctx context.Context, id uuid.UUID) (*domain.Product, error)
	CreateProduct(ctx context.Context, p *domain.Product) error
	UpdateProduct(ctx context.Context, id uuid.UUID, name, description string) error
	DeactivateProduct(ctx context.Context, id uuid.UUID) error
	ActivateProduct(ctx context.Context, id uuid.UUID) error
	CountActiveVariantsByProduct(ctx context.Context, productID uuid.UUID) (int, error)

	// Variants
	ListVariants(ctx context.Context, productTypeID string, productID *uuid.UUID, activeOnly bool) ([]domain.Variant, error)
	GetVariantByID(ctx context.Context, id uuid.UUID) (*domain.Variant, error)
	CreateVariant(ctx context.Context, v *domain.Variant) error
	UpdateVariantAttributes(ctx context.Context, id uuid.UUID, attributes map[string]any, canonicalKey string) error
	DeactivateVariant(ctx context.Context, id uuid.UUID) error
	ActivateVariant(ctx context.Context, id uuid.UUID) error

	// Prices
	GetPricesByVariantIDs(ctx context.Context, variantIDs []uuid.UUID, warehouseIDs []uuid.UUID) (map[uuid.UUID][]domain.PriceView, error)
	SetVariantPriceAtomic(ctx context.Context, variantID, warehouseID uuid.UUID, pricePEN *big.Rat, actorID *uuid.UUID, auditEntry *auditDomain.AuditEntry) error

	// Integrity checks
	IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error)
}

type pgxCatalogRepository struct {
	pool      *pgxpool.Pool
	auditRepo auditRepos.AuditRepository
}

func NewCatalogRepository(pool *pgxpool.Pool, auditRepo auditRepos.AuditRepository) CatalogRepository {
	return &pgxCatalogRepository{
		pool:      pool,
		auditRepo: auditRepo,
	}
}

// Product Types
func (r *pgxCatalogRepository) ListProductTypes(ctx context.Context) ([]domain.ProductType, error) {
	query := `
		SELECT id, name, description, measure_profile, price_unit, is_active, created_at, updated_at
		FROM product_types
		ORDER BY name ASC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error listando tipos de producto: %w", err)
	}
	defer rows.Close()

	var list []domain.ProductType
	for rows.Next() {
		var pt domain.ProductType
		if err := rows.Scan(
			&pt.ID, &pt.Name, &pt.Description, &pt.MeasureProfile, &pt.PriceUnit,
			&pt.IsActive, &pt.CreatedAt, &pt.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("error escaneando tipo de producto: %w", err)
		}
		list = append(list, pt)
	}
	return list, nil
}

func (r *pgxCatalogRepository) GetProductTypeByID(ctx context.Context, id string) (*domain.ProductType, error) {
	query := `
		SELECT id, name, description, measure_profile, price_unit, is_active, created_at, updated_at
		FROM product_types
		WHERE id = $1
	`
	var pt domain.ProductType
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&pt.ID, &pt.Name, &pt.Description, &pt.MeasureProfile, &pt.PriceUnit,
		&pt.IsActive, &pt.CreatedAt, &pt.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeProductTypeNotFound)
		}
		return nil, fmt.Errorf("error obteniendo tipo de producto: %w", err)
	}
	return &pt, nil
}

func (r *pgxCatalogRepository) DeactivateProductType(ctx context.Context, id string) error {
	query := `UPDATE product_types SET is_active = false, updated_at = now() WHERE id = $1`
	cmd, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("error desactivando tipo de producto: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeProductTypeNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) CountActiveProductsByType(ctx context.Context, typeID string) (int, error) {
	query := `SELECT COUNT(*) FROM products WHERE product_type_id = $1 AND is_active = true`
	var count int
	err := r.pool.QueryRow(ctx, query, typeID).Scan(&count)
	return count, err
}

// Attribute Definitions
func (r *pgxCatalogRepository) ListAttributeDefinitions(ctx context.Context, productTypeID string) ([]domain.AttributeDefinition, error) {
	query := `
		SELECT id, product_type_id, attribute_code, name, data_type, is_required, options, canonical_unit, display_order, created_at, updated_at
		FROM attribute_definitions
		WHERE product_type_id = $1
		ORDER BY display_order ASC, name ASC
	`
	rows, err := r.pool.Query(ctx, query, productTypeID)
	if err != nil {
		return nil, fmt.Errorf("error listando definiciones de atributos: %w", err)
	}
	defer rows.Close()

	var list []domain.AttributeDefinition
	for rows.Next() {
		var ad domain.AttributeDefinition
		if err := rows.Scan(
			&ad.ID, &ad.ProductTypeID, &ad.AttributeCode, &ad.Name, &ad.DataType,
			&ad.IsRequired, &ad.Options, &ad.CanonicalUnit, &ad.DisplayOrder,
			&ad.CreatedAt, &ad.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("error escaneando definicion de atributo: %w", err)
		}
		list = append(list, ad)
	}
	return list, nil
}

func (r *pgxCatalogRepository) GetAttributeDefinition(ctx context.Context, productTypeID, attributeCode string) (*domain.AttributeDefinition, error) {
	query := `
		SELECT id, product_type_id, attribute_code, name, data_type, is_required, options, canonical_unit, display_order, created_at, updated_at
		FROM attribute_definitions
		WHERE product_type_id = $1 AND attribute_code = $2
	`
	var ad domain.AttributeDefinition
	err := r.pool.QueryRow(ctx, query, productTypeID, attributeCode).Scan(
		&ad.ID, &ad.ProductTypeID, &ad.AttributeCode, &ad.Name, &ad.DataType,
		&ad.IsRequired, &ad.Options, &ad.CanonicalUnit, &ad.DisplayOrder,
		&ad.CreatedAt, &ad.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeNotFound)
		}
		return nil, fmt.Errorf("error obteniendo definicion de atributo: %w", err)
	}
	return &ad, nil
}

func (r *pgxCatalogRepository) UpdateAttributeDefinition(ctx context.Context, def *domain.AttributeDefinition) error {
	query := `
		UPDATE attribute_definitions
		SET name = $1, options = $2, is_required = $3, display_order = $4, updated_at = now()
		WHERE product_type_id = $5 AND attribute_code = $6
	`
	cmd, err := r.pool.Exec(ctx, query, def.Name, def.Options, def.IsRequired, def.DisplayOrder, def.ProductTypeID, def.AttributeCode)
	if err != nil {
		return fmt.Errorf("error actualizando atributo: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) CountVariantsUsingEnumOption(ctx context.Context, productTypeID, attributeCode, option string) (int, error) {
	query := `SELECT COUNT(*) FROM variants WHERE product_type_id = $1 AND attributes->>$2 = $3`
	var count int
	err := r.pool.QueryRow(ctx, query, productTypeID, attributeCode, option).Scan(&count)
	return count, err
}

// Products
func (r *pgxCatalogRepository) ListProducts(ctx context.Context, productTypeID string) ([]domain.Product, error) {
	query := `
		SELECT id, product_type_id, code, name, description, is_active, created_at, updated_at
		FROM products
		WHERE ($1 = '' OR product_type_id = $1)
		ORDER BY name ASC
	`
	rows, err := r.pool.Query(ctx, query, productTypeID)
	if err != nil {
		return nil, fmt.Errorf("error listando productos: %w", err)
	}
	defer rows.Close()

	var list []domain.Product
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(
			&p.ID, &p.ProductTypeID, &p.Code, &p.Name, &p.Description,
			&p.IsActive, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("error escaneando producto: %w", err)
		}
		list = append(list, p)
	}
	return list, nil
}

func (r *pgxCatalogRepository) GetProductByID(ctx context.Context, id uuid.UUID) (*domain.Product, error) {
	query := `
		SELECT id, product_type_id, code, name, description, is_active, created_at, updated_at
		FROM products
		WHERE id = $1
	`
	var p domain.Product
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&p.ID, &p.ProductTypeID, &p.Code, &p.Name, &p.Description,
		&p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeProductNotFound)
		}
		return nil, fmt.Errorf("error obteniendo producto: %w", err)
	}
	return &p, nil
}

func (r *pgxCatalogRepository) CreateProduct(ctx context.Context, p *domain.Product) error {
	query := `
		INSERT INTO products (id, product_type_id, code, name, description, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	_, err := r.pool.Exec(ctx, query, p.ID, p.ProductTypeID, p.Code, p.Name, p.Description, p.IsActive)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperrors.NewWithMessage(apperrors.CodeConflict, "el código de producto ya existe")
		}
		return fmt.Errorf("error insertando producto: %w", err)
	}
	return nil
}

func (r *pgxCatalogRepository) UpdateProduct(ctx context.Context, id uuid.UUID, name, description string) error {
	query := `UPDATE products SET name = $1, description = $2, updated_at = now() WHERE id = $3`
	cmd, err := r.pool.Exec(ctx, query, name, description, id)
	if err != nil {
		return fmt.Errorf("error actualizando producto: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeProductNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) DeactivateProduct(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE products SET is_active = false, updated_at = now() WHERE id = $1`
	cmd, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("error desactivando producto: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeProductNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) ActivateProduct(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE products SET is_active = true, updated_at = now() WHERE id = $1`
	cmd, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("error reactivando producto: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeProductNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) CountActiveVariantsByProduct(ctx context.Context, productID uuid.UUID) (int, error) {
	query := `SELECT COUNT(*) FROM variants WHERE product_id = $1 AND is_active = true`
	var count int
	err := r.pool.QueryRow(ctx, query, productID).Scan(&count)
	return count, err
}

// Variants
func (r *pgxCatalogRepository) ListVariants(ctx context.Context, productTypeID string, productID *uuid.UUID, activeOnly bool) ([]domain.Variant, error) {
	query := `
		SELECT id, product_id, product_type_id, sku, attributes, canonical_key, is_active, created_at, updated_at
		FROM variants
		WHERE ($1 = '' OR product_type_id = $1)
		  AND ($2::uuid IS NULL OR product_id = $2)
		  AND (NOT $3 OR is_active = true)
		ORDER BY created_at ASC
	`
	rows, err := r.pool.Query(ctx, query, productTypeID, productID, activeOnly)
	if err != nil {
		return nil, fmt.Errorf("error listando variantes: %w", err)
	}
	defer rows.Close()

	var list []domain.Variant
	for rows.Next() {
		var v domain.Variant
		var attrsJSON []byte
		if err := rows.Scan(
			&v.ID, &v.ProductID, &v.ProductTypeID, &v.SKU,
			&attrsJSON, &v.CanonicalKey, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("error escaneando variante: %w", err)
		}
		if len(attrsJSON) > 0 {
			if err := json.Unmarshal(attrsJSON, &v.Attributes); err != nil {
				return nil, fmt.Errorf("error deserializando atributos de variante: %w", err)
			}
		}
		list = append(list, v)
	}
	return list, nil
}

func (r *pgxCatalogRepository) GetVariantByID(ctx context.Context, id uuid.UUID) (*domain.Variant, error) {
	query := `
		SELECT id, product_id, product_type_id, sku, attributes, canonical_key, is_active, created_at, updated_at
		FROM variants
		WHERE id = $1
	`
	var v domain.Variant
	var attrsJSON []byte
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&v.ID, &v.ProductID, &v.ProductTypeID, &v.SKU,
		&attrsJSON, &v.CanonicalKey, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeVariantNotFound)
		}
		return nil, fmt.Errorf("error obteniendo variante: %w", err)
	}
	if len(attrsJSON) > 0 {
		if err := json.Unmarshal(attrsJSON, &v.Attributes); err != nil {
			return nil, fmt.Errorf("error deserializando atributos: %w", err)
		}
	}
	return &v, nil
}

func (r *pgxCatalogRepository) CreateVariant(ctx context.Context, v *domain.Variant) error {
	query := `
		INSERT INTO variants (id, product_id, product_type_id, sku, attributes, canonical_key, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	if v.ID == uuid.Nil {
		v.ID = uuid.New()
	}
	attrsJSON, err := json.Marshal(v.Attributes)
	if err != nil {
		return fmt.Errorf("error serializando atributos: %w", err)
	}

	_, err = r.pool.Exec(ctx, query, v.ID, v.ProductID, v.ProductTypeID, v.SKU, attrsJSON, v.CanonicalKey, v.IsActive)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "uq_variants_type_canonical_key" {
				return apperrors.New(apperrors.CodeDuplicateVariant)
			}
			return apperrors.NewWithMessage(apperrors.CodeConflict, "el SKU o clave de variante ya existe")
		}
		return fmt.Errorf("error insertando variante: %w", err)
	}
	return nil
}

func (r *pgxCatalogRepository) UpdateVariantAttributes(ctx context.Context, id uuid.UUID, attributes map[string]any, canonicalKey string) error {
	query := `
		UPDATE variants
		SET attributes = $1, canonical_key = $2, updated_at = now()
		WHERE id = $3
	`
	attrsJSON, err := json.Marshal(attributes)
	if err != nil {
		return fmt.Errorf("error serializando atributos: %w", err)
	}

	cmd, err := r.pool.Exec(ctx, query, attrsJSON, canonicalKey, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperrors.New(apperrors.CodeDuplicateVariant)
		}
		return fmt.Errorf("error actualizando atributos de variante: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeVariantNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) DeactivateVariant(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE variants SET is_active = false, updated_at = now() WHERE id = $1`
	cmd, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("error desactivando variante: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeVariantNotFound)
	}
	return nil
}

func (r *pgxCatalogRepository) ActivateVariant(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE variants SET is_active = true, updated_at = now() WHERE id = $1`
	cmd, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("error activando variante: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return apperrors.New(apperrors.CodeVariantNotFound)
	}
	return nil
}

// Prices
func (r *pgxCatalogRepository) GetPricesByVariantIDs(ctx context.Context, variantIDs []uuid.UUID, warehouseIDs []uuid.UUID) (map[uuid.UUID][]domain.PriceView, error) {
	result := make(map[uuid.UUID][]domain.PriceView)
	if len(variantIDs) == 0 {
		return result, nil
	}

	query := `
		SELECT vp.variant_id, vp.warehouse_id, w.code, vp.price_pen, pt.price_unit
		FROM variant_prices vp
		JOIN warehouses w ON w.id = vp.warehouse_id
		JOIN variants v ON v.id = vp.variant_id
		JOIN product_types pt ON pt.id = v.product_type_id
		WHERE vp.variant_id = ANY($1)
		  AND vp.valid_to IS NULL
		  AND ($2::uuid[] IS NULL OR vp.warehouse_id = ANY($2))
		ORDER BY w.code ASC
	`
	rows, err := r.pool.Query(ctx, query, variantIDs, warehouseIDs)
	if err != nil {
		return nil, fmt.Errorf("error consultando precios vigentes: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var vID uuid.UUID
		var pv domain.PriceView
		var priceNum float64
		if err := rows.Scan(&vID, &pv.WarehouseID, &pv.WarehouseCode, &priceNum, &pv.PriceUnit); err != nil {
			return nil, fmt.Errorf("error escaneando precio: %w", err)
		}
		pv.Price = fmt.Sprintf("%.4f", priceNum)
		result[vID] = append(result[vID], pv)
	}
	return result, nil
}

func (r *pgxCatalogRepository) SetVariantPriceAtomic(
	ctx context.Context,
	variantID, warehouseID uuid.UUID,
	pricePEN *big.Rat,
	actorID *uuid.UUID,
	auditEntry *auditDomain.AuditEntry,
) error {
	// Iniciar transacción explícita
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("error iniciando transaccion: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Bloquear la fila de precio vigente actual si existe
	var currentPriceID uuid.UUID
	var currentPrice float64
	var currentValidFrom time.Time

	err = tx.QueryRow(ctx, `
		SELECT id, price_pen, valid_from
		FROM variant_prices
		WHERE variant_id = $1 AND warehouse_id = $2 AND valid_to IS NULL
		FOR UPDATE
	`, variantID, warehouseID).Scan(&currentPriceID, &currentPrice, &currentValidFrom)

	if err == nil {
		// Cerrar vigencia anterior usando exactamente el reloj de PostgreSQL transaction_timestamp()
		_, err = tx.Exec(ctx, `
			UPDATE variant_prices
			SET valid_to = transaction_timestamp()
			WHERE id = $1
		`, currentPriceID)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && (pgErr.Code == "23514" || pgErr.Code == "23P01") {
				return apperrors.NewWithMessage(apperrors.CodeConflict, "conflicto de vigencia de precio con la hora del servidor")
			}
			return fmt.Errorf("error cerrando vigencia anterior de precio: %w", err)
		}
		if auditEntry != nil {
			auditEntry.OldData = map[string]any{
				"price": fmt.Sprintf("%.4f", currentPrice),
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("error verificando precio vigente: %w", err)
	}

	// 2. Insertar nuevo precio vigente a partir de transaction_timestamp()
	priceStr := pricePEN.FloatString(4)
	_, err = tx.Exec(ctx, `
		INSERT INTO variant_prices (variant_id, warehouse_id, price_pen, valid_from, valid_to, created_by)
		VALUES ($1, $2, $3::numeric, transaction_timestamp(), NULL, $4)
	`, variantID, warehouseID, priceStr, actorID)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			// 23P01: exclusion_violation, 23505: unique_violation, 23514: check_violation
			if pgErr.Code == "23P01" || pgErr.Code == "23505" || pgErr.Code == "23514" {
				return apperrors.NewWithMessage(apperrors.CodeConflict, "conflicto temporal o precio concurrente ya registrado")
			}
		}
		return fmt.Errorf("error insertando nuevo precio: %w", err)
	}

	// 3. Escribir auditoría dentro de la misma transacción
	if auditEntry != nil {
		auditEntry.NewData = map[string]any{
			"price":        priceStr,
			"variant_id":   variantID.String(),
			"warehouse_id": warehouseID.String(),
		}
		if err := r.auditRepo.InsertTx(ctx, tx, auditEntry); err != nil {
			return fmt.Errorf("error registrando auditoria en transaccion: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *pgxCatalogRepository) IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	query := `SELECT is_active FROM warehouses WHERE id = $1`
	var active bool
	err := r.pool.QueryRow(ctx, query, warehouseID).Scan(&active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return active, nil
}
