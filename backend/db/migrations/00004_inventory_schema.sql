-- +goose Up
-- =============================================================================
-- Migración 00004: Esquema de Inventario, Saldos, Movimientos e Inmutabilidad
-- =============================================================================

-- 1. Ampliación de Sedes (configuración de stock negativo)
ALTER TABLE warehouses ADD COLUMN IF NOT EXISTS allow_negative_stock BOOLEAN NOT NULL DEFAULT false;

-- 2. Motivos de Movimiento Configurables (movement_reasons)
CREATE TABLE IF NOT EXISTS movement_reasons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    applies_to VARCHAR(30) NOT NULL,
    requires_observation BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_movement_reasons_applies_to CHECK (
        applies_to IN ('ingreso', 'salida', 'ajuste', 'apertura', 'reversion', 'transferencia', 'corte')
    )
);

-- Siembra idempotente de motivos canónicos base
INSERT INTO movement_reasons (code, name, applies_to, requires_observation, is_active) VALUES
    ('compra_aserradero', 'Compra en Aserradero', 'ingreso', false, true),
    ('venta_mostrador', 'Venta en Mostrador', 'salida', false, true),
    ('consumo_interno', 'Consumo Interno / Uso Local', 'salida', true, true),
    ('merma_danio', 'Merma por Daño o Deterioro', 'salida', true, true),
    ('danio_almacen', 'Daño o Rotura en Almacén', 'salida', true, true),
    ('muestra_comercial', 'Muestra Comercial / Entrega sin Costo', 'salida', true, true),
    ('devolucion_proveedor', 'Devolución a Proveedor', 'salida', true, true),
    ('ajuste_conteo_positivo', 'Ajuste Físico Sobrante', 'ajuste', true, true),
    ('ajuste_conteo_negativo', 'Ajuste Físico Faltante', 'ajuste', true, true),
    ('apertura_inventario', 'Apertura de Inventario Inicial', 'apertura', false, true),
    ('anulacion_error', 'Reversión por Error de Digitador', 'reversion', true, true)
ON CONFLICT (code) DO NOTHING;

-- 3. Cabecera Inmutable de Movimientos (movement_documents)
CREATE TABLE IF NOT EXISTS movement_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    document_type VARCHAR(30) NOT NULL,
    reason_id UUID REFERENCES movement_reasons(id) ON DELETE RESTRICT,
    entry_date DATE,
    supplier VARCHAR(150),
    reference_text VARCHAR(255),
    observations TEXT,
    reversal_of_id UUID UNIQUE REFERENCES movement_documents(id) ON DELETE RESTRICT,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_movement_documents_type CHECK (
        document_type IN ('apertura', 'ingreso', 'salida', 'ajuste', 'reversion', 'transferencia', 'corte')
    )
);

CREATE INDEX IF NOT EXISTS idx_movement_documents_warehouse_created ON movement_documents (warehouse_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_movement_documents_type ON movement_documents (document_type);
CREATE INDEX IF NOT EXISTS idx_movement_documents_user ON movement_documents (user_id);

-- 4. Líneas Inmutables de Movimiento (movement_lines)
-- seq BIGINT GENERATED ALWAYS AS IDENTITY proporciona orden estrictamente monótono para el Kardex
CREATE TABLE IF NOT EXISTS movement_lines (
    seq BIGINT GENERATED ALWAYS AS IDENTITY,
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES movement_documents(id) ON DELETE RESTRICT,
    variant_id UUID NOT NULL REFERENCES variants(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    quantity_delta INTEGER NOT NULL,
    is_unstocked_exit BOOLEAN NOT NULL DEFAULT false,
    reverses_line_id UUID UNIQUE REFERENCES movement_lines(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_movement_lines_quantity_delta CHECK (quantity_delta != 0)
);

CREATE INDEX IF NOT EXISTS idx_movement_lines_seq ON movement_lines (seq ASC);
CREATE INDEX IF NOT EXISTS idx_movement_lines_kardex_order ON movement_lines (warehouse_id, variant_id, seq ASC);
CREATE INDEX IF NOT EXISTS idx_movement_lines_variant_warehouse ON movement_lines (variant_id, warehouse_id);
CREATE INDEX IF NOT EXISTS idx_movement_lines_document ON movement_lines (document_id);
CREATE INDEX IF NOT EXISTS idx_movement_lines_unstocked ON movement_lines (variant_id, warehouse_id) WHERE is_unstocked_exit = true;

-- 5. Tabla Append-Only de Costos de Líneas (movement_line_costs)
-- La decisión de negocio sobre el flujo de costos sigue pendiente; la tabla queda modelada como inserción única.
CREATE TABLE IF NOT EXISTS movement_line_costs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    line_id UUID UNIQUE NOT NULL REFERENCES movement_lines(id) ON DELETE RESTRICT,
    unit_cost NUMERIC(14,4) NOT NULL CHECK (unit_cost >= 0),
    registered_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 6. Saldos Físicos de Inventario (stock_balances)
CREATE TABLE IF NOT EXISTS stock_balances (
    variant_id UUID NOT NULL REFERENCES variants(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    current_stock INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (variant_id, warehouse_id)
);

-- 7. Configuración de Stock Mínimo por Sede (variant_min_stocks)
-- Restricción estricta de borrado (ON DELETE RESTRICT) para proteger auditoría e historial
CREATE TABLE IF NOT EXISTS variant_min_stocks (
    variant_id UUID NOT NULL REFERENCES variants(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    quantity INTEGER NOT NULL CHECK (quantity >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (variant_id, warehouse_id)
);

-- 8. Tabla Outbox para Eventos y Notificaciones (outbox_events)
CREATE TABLE IF NOT EXISTS outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type VARCHAR(50) NOT NULL,
    dedup_key VARCHAR(100),
    payload JSONB NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    CONSTRAINT chk_outbox_events_status CHECK (status IN ('pending', 'published', 'failed'))
);

-- Deduplicación activa de eventos pendientes: eventos publicados no bloquean nuevas emisiones
CREATE UNIQUE INDEX IF NOT EXISTS uq_outbox_active_dedup ON outbox_events (dedup_key) WHERE status = 'pending' AND dedup_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_outbox_pending ON outbox_events (status, created_at) WHERE status = 'pending';

-- 9. Alertas Visibles para el Dueño (alerts)
CREATE TABLE IF NOT EXISTS alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    alert_type VARCHAR(50) NOT NULL,
    dedup_key VARCHAR(100),
    severity VARCHAR(20) NOT NULL DEFAULT 'warning',
    payload JSONB NOT NULL,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_alerts_severity CHECK (severity IN ('info', 'warning', 'critical'))
);

-- Deduplicación activa: mientras resolved_at sea NULL, no se repite la misma alerta
CREATE UNIQUE INDEX IF NOT EXISTS uq_alerts_active_dedup ON alerts (dedup_key) WHERE resolved_at IS NULL AND dedup_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_alerts_unresolved ON alerts (severity, created_at) WHERE resolved_at IS NULL;

-- 10. Claves de Idempotencia para Operaciones Críticas (idempotency_keys)
-- Inserción dentro de la misma transacción de negocio con retención de respuesta guardada
CREATE TABLE IF NOT EXISTS idempotency_keys (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    endpoint VARCHAR(100) NOT NULL,
    key VARCHAR(64) NOT NULL,
    request_hash VARCHAR(64) NOT NULL,
    response_status INTEGER NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, endpoint, key)
);

CREATE INDEX IF NOT EXISTS idx_idempotency_expires ON idempotency_keys (expires_at);

-- =============================================================================
-- TRIGGERS DE SEGURIDAD, INMUTABILIDAD Y COHERENCIA
-- =============================================================================

-- A. Función genérica de inmutabilidad
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_prevent_modification()
RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'table % is strictly immutable; update, delete and truncate are forbidden', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Triggers de inmutabilidad FOR EACH ROW (UPDATE/DELETE) y BEFORE TRUNCATE
CREATE TRIGGER trg_no_update_delete_movement_docs
BEFORE UPDATE OR DELETE ON movement_documents
FOR EACH ROW EXECUTE FUNCTION trg_prevent_modification();

CREATE TRIGGER trg_no_truncate_movement_docs
BEFORE TRUNCATE ON movement_documents
FOR EACH STATEMENT EXECUTE FUNCTION trg_prevent_modification();

CREATE TRIGGER trg_no_update_delete_movement_lines
BEFORE UPDATE OR DELETE ON movement_lines
FOR EACH ROW EXECUTE FUNCTION trg_prevent_modification();

CREATE TRIGGER trg_no_truncate_movement_lines
BEFORE TRUNCATE ON movement_lines
FOR EACH STATEMENT EXECUTE FUNCTION trg_prevent_modification();

CREATE TRIGGER trg_no_update_delete_movement_line_costs
BEFORE UPDATE OR DELETE ON movement_line_costs
FOR EACH ROW EXECUTE FUNCTION trg_prevent_modification();

CREATE TRIGGER trg_no_truncate_movement_line_costs
BEFORE TRUNCATE ON movement_line_costs
FOR EACH STATEMENT EXECUTE FUNCTION trg_prevent_modification();

-- B. Trigger de Coherencia de Sede (Cabecera vs Línea)
-- Nota para Fase 5: En documentos de tipo "transferencia", las líneas pertenecen a sedes distintas
-- (origen y destino) y deben sumar cero en el balance global.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_enforce_movement_line_warehouse()
RETURNS trigger AS $$
DECLARE
    v_doc_type VARCHAR(30);
    v_doc_warehouse UUID;
BEGIN
    SELECT document_type, warehouse_id INTO v_doc_type, v_doc_warehouse
    FROM movement_documents WHERE id = NEW.document_id;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'movement_document with id % does not exist', NEW.document_id;
    END IF;

    IF v_doc_type != 'transferencia' AND NEW.warehouse_id IS DISTINCT FROM v_doc_warehouse THEN
        RAISE EXCEPTION 'movement_line warehouse_id (%) must match document warehouse_id (%) for %', 
            NEW.warehouse_id, v_doc_warehouse, v_doc_type;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_check_line_warehouse_match
BEFORE INSERT ON movement_lines
FOR EACH ROW EXECUTE FUNCTION trg_enforce_movement_line_warehouse();

-- C. Trigger de Validación de Reversión (delta opuesto exacto, misma variante y misma sede)
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_validate_reversion_line()
RETURNS trigger AS $$
DECLARE
    v_orig_delta INT;
    v_orig_variant UUID;
    v_orig_warehouse UUID;
BEGIN
    IF NEW.reverses_line_id IS NOT NULL THEN
        SELECT quantity_delta, variant_id, warehouse_id
        INTO v_orig_delta, v_orig_variant, v_orig_warehouse
        FROM movement_lines
        WHERE id = NEW.reverses_line_id;

        IF NOT FOUND THEN
            RAISE EXCEPTION 'original line % to reverse does not exist', NEW.reverses_line_id;
        END IF;

        IF NEW.variant_id IS DISTINCT FROM v_orig_variant THEN
            RAISE EXCEPTION 'reversion line variant_id (%) must match original variant_id (%)',
                NEW.variant_id, v_orig_variant;
        END IF;

        IF NEW.warehouse_id IS DISTINCT FROM v_orig_warehouse THEN
            RAISE EXCEPTION 'reversion line warehouse_id (%) must match original warehouse_id (%)',
                NEW.warehouse_id, v_orig_warehouse;
        END IF;

        IF NEW.quantity_delta != -v_orig_delta THEN
            RAISE EXCEPTION 'reversion quantity_delta (%) must be exactly opposite to original delta (%)',
                NEW.quantity_delta, v_orig_delta;
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_check_reversion_delta
BEFORE INSERT ON movement_lines
FOR EACH ROW EXECUTE FUNCTION trg_validate_reversion_line();

-- D. Trigger de Defensa de Saldo No Negativo en stock_balances
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_enforce_stock_balance_positive()
RETURNS trigger AS $$
DECLARE
    v_allow_negative BOOLEAN;
BEGIN
    -- Rechazar solo si el saldo nuevo es negativo Y es menor que el anterior (empeora el déficit),
    -- o si es INSERT con saldo negativo. Regularizaciones que aumenten el saldo negativo hacia cero se permiten.
    IF NEW.current_stock < 0 AND (TG_OP = 'INSERT' OR NEW.current_stock < OLD.current_stock) THEN
        SELECT allow_negative_stock INTO v_allow_negative
        FROM warehouses WHERE id = NEW.warehouse_id;

        IF NOT FOUND THEN
            RAISE EXCEPTION 'warehouse with id % does not exist', NEW.warehouse_id;
        END IF;

        IF NOT v_allow_negative THEN
            RAISE EXCEPTION 'stock balance cannot be negative (% < 0) for warehouse % (allow_negative_stock is false)',
                NEW.current_stock, NEW.warehouse_id;
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trg_stock_balance_no_negative
BEFORE UPDATE OR INSERT ON stock_balances
FOR EACH ROW EXECUTE FUNCTION trg_enforce_stock_balance_positive();

-- =============================================================================
-- PERMISOS RELACIONALES ESTRICTOS PARA EL ROL DE APLICACIÓN (maderera_app)
-- No se usa IF EXISTS: si el rol no existe, la migración falla ruidosamente.
-- =============================================================================
REVOKE UPDATE, DELETE, TRUNCATE ON TABLE movement_documents, movement_lines, movement_line_costs FROM maderera_app;
GRANT SELECT, INSERT ON TABLE movement_documents, movement_lines, movement_line_costs TO maderera_app;

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE 
    movement_reasons, 
    stock_balances, 
    variant_min_stocks, 
    outbox_events, 
    alerts, 
    idempotency_keys 
TO maderera_app;

-- +goose Down
DROP TRIGGER IF EXISTS trg_stock_balance_no_negative ON stock_balances;
DROP FUNCTION IF EXISTS trg_enforce_stock_balance_positive();

DROP TRIGGER IF EXISTS trg_check_reversion_delta ON movement_lines;
DROP FUNCTION IF EXISTS trg_validate_reversion_line();

DROP TRIGGER IF EXISTS trg_check_line_warehouse_match ON movement_lines;
DROP FUNCTION IF EXISTS trg_enforce_movement_line_warehouse();

DROP TRIGGER IF EXISTS trg_no_truncate_movement_line_costs ON movement_line_costs;
DROP TRIGGER IF EXISTS trg_no_update_delete_movement_line_costs ON movement_line_costs;
DROP TRIGGER IF EXISTS trg_no_truncate_movement_lines ON movement_lines;
DROP TRIGGER IF EXISTS trg_no_update_delete_movement_lines ON movement_lines;
DROP TRIGGER IF EXISTS trg_no_truncate_movement_docs ON movement_documents;
DROP TRIGGER IF EXISTS trg_no_update_delete_movement_docs ON movement_documents;
DROP FUNCTION IF EXISTS trg_prevent_modification();

DROP TABLE IF EXISTS idempotency_keys CASCADE;
DROP TABLE IF EXISTS alerts CASCADE;
DROP TABLE IF EXISTS outbox_events CASCADE;
DROP TABLE IF EXISTS variant_min_stocks CASCADE;
DROP TABLE IF EXISTS stock_balances CASCADE;
DROP TABLE IF EXISTS movement_line_costs CASCADE;
DROP TABLE IF EXISTS movement_lines CASCADE;
DROP TABLE IF EXISTS movement_documents CASCADE;
DROP TABLE IF EXISTS movement_reasons CASCADE;
ALTER TABLE warehouses DROP COLUMN IF EXISTS allow_negative_stock;
