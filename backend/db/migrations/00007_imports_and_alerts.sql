-- +goose Up
-- 00007_imports_and_alerts.sql
-- Fase 6: Carga inicial por importación (import_batches, import_batch_rows) y extensión de alerts

-- 1. Tabla de lotes de importación (import_batches)
-- Fiel al modelo: contadores (total_rows, valid_rows, error_rows) no se persisten aquí, se derivan de import_batch_rows.
CREATE TABLE IF NOT EXISTS import_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    status VARCHAR(20) NOT NULL DEFAULT 'validando',
    file_name TEXT NOT NULL,
    file_hash TEXT NOT NULL,
    business_date DATE NOT NULL,
    movement_document_id UUID REFERENCES movement_documents(id) ON DELETE RESTRICT,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    confirmed_at TIMESTAMPTZ,
    confirmed_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    CONSTRAINT chk_import_batches_status CHECK (status IN ('validando', 'vista_previa', 'confirmado', 'fallido', 'cancelado')),
    CONSTRAINT chk_import_batches_confirmed CHECK (
        (status = 'confirmado' AND confirmed_at IS NOT NULL AND confirmed_by IS NOT NULL AND movement_document_id IS NOT NULL)
        OR (status <> 'confirmado')
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_import_batches_confirmed_file ON import_batches (warehouse_id, file_hash) WHERE status = 'confirmado';
CREATE INDEX IF NOT EXISTS idx_import_batches_warehouse ON import_batches (warehouse_id, created_at);

-- 2. Tabla de filas de importación (import_batch_rows)
-- CHECK estricto: error_message obligatorio y no vacío si status='error', y NULL si status <> 'error'.
CREATE TABLE IF NOT EXISTS import_batch_rows (
    id BIGSERIAL PRIMARY KEY,
    batch_id UUID NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
    row_number INTEGER NOT NULL,
    raw_data JSONB NOT NULL,
    status VARCHAR(20) NOT NULL,
    error_message TEXT,
    variant_id UUID REFERENCES variants(id) ON DELETE RESTRICT,
    quantity INTEGER,
    unit_cost NUMERIC(12, 4),
    CONSTRAINT chk_import_batch_rows_row_number CHECK (row_number > 0),
    CONSTRAINT chk_import_batch_rows_quantity CHECK (quantity IS NULL OR quantity > 0),
    CONSTRAINT chk_import_batch_rows_unit_cost CHECK (unit_cost IS NULL OR unit_cost >= 0),
    CONSTRAINT chk_import_batch_rows_status CHECK (status IN ('valida', 'error', 'importada')),
    CONSTRAINT chk_import_batch_rows_error_message CHECK (
        (status = 'error' AND error_message IS NOT NULL AND length(trim(error_message)) > 0)
        OR (status <> 'error' AND error_message IS NULL)
    ),
    CONSTRAINT uq_import_batch_rows_batch_row UNIQUE (batch_id, row_number)
);

CREATE INDEX IF NOT EXISTS idx_import_batch_rows_status ON import_batch_rows (batch_id, status);

-- 3. Extensión de alerts con resolved_by para auditoría de resolución manual
ALTER TABLE alerts ADD COLUMN IF NOT EXISTS resolved_by UUID REFERENCES users(id) ON DELETE SET NULL;

-- 4. Permisos DML para el usuario aplicativo maderera_app
GRANT SELECT, INSERT, UPDATE, DELETE ON import_batches TO maderera_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON import_batch_rows TO maderera_app;
GRANT USAGE, SELECT ON SEQUENCE import_batch_rows_id_seq TO maderera_app;

-- +goose Down
REVOKE SELECT, INSERT, UPDATE, DELETE ON import_batch_rows FROM maderera_app;
REVOKE SELECT, INSERT, UPDATE, DELETE ON import_batches FROM maderera_app;
REVOKE USAGE, SELECT ON SEQUENCE import_batch_rows_id_seq FROM maderera_app;

ALTER TABLE alerts DROP COLUMN IF EXISTS resolved_by;
DROP TABLE IF EXISTS import_batch_rows CASCADE;
DROP TABLE IF EXISTS import_batches CASCADE;
