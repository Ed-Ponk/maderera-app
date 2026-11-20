-- +goose Up
-- =============================================================================
-- Migración 00006: Esquema de Transferencias entre Sedes y Cortes Atómicos
-- =============================================================================

-- 1. Tablas de Transferencia entre Sedes
CREATE TABLE IF NOT EXISTS transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    origin_warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    destination_warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    status VARCHAR(20) NOT NULL DEFAULT 'despachada',
    dispatch_document_id UUID UNIQUE NOT NULL REFERENCES movement_documents(id) ON DELETE RESTRICT,
    receive_document_id UUID UNIQUE REFERENCES movement_documents(id) ON DELETE RESTRICT,
    cancel_document_id UUID UNIQUE REFERENCES movement_documents(id) ON DELETE RESTRICT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    received_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    cancelled_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    dispatched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    received_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    CONSTRAINT chk_transfers_status CHECK (status IN ('despachada', 'recibida', 'anulada')),
    CONSTRAINT chk_transfers_different_warehouses CHECK (origin_warehouse_id != destination_warehouse_id)
);

CREATE INDEX IF NOT EXISTS idx_transfers_status ON transfers (status);
CREATE INDEX IF NOT EXISTS idx_transfers_origin ON transfers (origin_warehouse_id);
CREATE INDEX IF NOT EXISTS idx_transfers_destination ON transfers (destination_warehouse_id);
CREATE INDEX IF NOT EXISTS idx_transfers_dispatched_at ON transfers (dispatched_at DESC);

CREATE TABLE IF NOT EXISTS transfer_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id UUID NOT NULL REFERENCES transfers(id) ON DELETE CASCADE,
    variant_id UUID NOT NULL REFERENCES variants(id) ON DELETE RESTRICT,
    quantity_dispatched INTEGER NOT NULL CHECK (quantity_dispatched > 0),
    quantity_received INTEGER CHECK (quantity_received >= 0),
    difference_reason VARCHAR(30) CHECK (difference_reason IS NULL OR difference_reason IN ('faltante', 'danado')),
    difference_observation TEXT,
    source_movement_line_id UUID REFERENCES movement_lines(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_transfer_lines_quantities CHECK (
        quantity_received IS NULL OR quantity_received <= quantity_dispatched
    ),
    CONSTRAINT chk_transfer_lines_difference_consistency CHECK (
        (quantity_received IS NULL AND difference_reason IS NULL) OR
        (quantity_received IS NOT NULL AND quantity_received = quantity_dispatched AND difference_reason IS NULL) OR
        (quantity_received IS NOT NULL AND quantity_received < quantity_dispatched AND difference_reason IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_transfer_lines_transfer ON transfer_lines (transfer_id);
CREATE INDEX IF NOT EXISTS idx_transfer_lines_variant ON transfer_lines (variant_id);
CREATE INDEX IF NOT EXISTS idx_transfer_lines_source_line ON transfer_lines (source_movement_line_id);

-- 2. Columnas y Vínculos de Corte y Recepción en Movimientos
ALTER TABLE movement_documents
    ADD COLUMN IF NOT EXISTS cut_id UUID UNIQUE,
    ADD COLUMN IF NOT EXISTS waste_reason_id UUID REFERENCES movement_reasons(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS waste_observation TEXT;

ALTER TABLE movement_lines
    ADD COLUMN IF NOT EXISTS parent_line_id UUID REFERENCES movement_lines(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS source_entry_line_id UUID REFERENCES movement_lines(id) ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS idx_movement_lines_parent_line ON movement_lines (parent_line_id) WHERE parent_line_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_movement_lines_source_entry ON movement_lines (source_entry_line_id) WHERE source_entry_line_id IS NOT NULL;

-- 3. Siembra de Motivos Canónicos de Transferencia y Corte
INSERT INTO movement_reasons (code, name, applies_to, requires_observation, requires_reference, is_active) VALUES
    ('transferencia_inter_sedes', 'Transferencia entre Sedes', 'transferencia', false, false, true),
    ('corte_retazos', 'Transformación por Corte de Pieza', 'corte', false, false, true),
    ('merma_corte', 'Merma por Aserrado o Corte', 'corte', true, false, true)
ON CONFLICT (code) DO NOTHING;

-- 4. Permisos Relacionales para el Rol de Aplicación (maderera_app)
GRANT SELECT, INSERT, UPDATE ON TABLE transfers, transfer_lines TO maderera_app;
REVOKE DELETE, TRUNCATE ON TABLE transfers, transfer_lines FROM maderera_app;

-- +goose Down
REVOKE SELECT, INSERT, UPDATE ON TABLE transfers, transfer_lines FROM maderera_app;

DELETE FROM movement_reasons WHERE code IN ('transferencia_inter_sedes', 'corte_retazos', 'merma_corte');

DROP INDEX IF EXISTS idx_movement_lines_source_entry;
DROP INDEX IF EXISTS idx_movement_lines_parent_line;

ALTER TABLE movement_lines
    DROP COLUMN IF EXISTS source_entry_line_id,
    DROP COLUMN IF EXISTS parent_line_id;

ALTER TABLE movement_documents
    DROP COLUMN IF EXISTS waste_observation,
    DROP COLUMN IF EXISTS waste_reason_id,
    DROP COLUMN IF EXISTS cut_id;

DROP TABLE IF EXISTS transfer_lines CASCADE;
DROP TABLE IF EXISTS transfers CASCADE;
