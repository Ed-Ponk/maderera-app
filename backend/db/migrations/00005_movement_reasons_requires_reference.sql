-- +goose Up
-- =============================================================================
-- Migración 00005: Columna requires_reference en movement_reasons
-- Permite que los motivos de movimiento configuren de manera declarativa
-- la obligatoriedad de comprobante / documento de referencia (p. ej. venta en mostrador).
-- =============================================================================

ALTER TABLE movement_reasons ADD COLUMN IF NOT EXISTS requires_reference BOOLEAN NOT NULL DEFAULT false;

-- Actualizar motivo venta_mostrador para exigir referencia de comprobante
UPDATE movement_reasons SET requires_reference = true WHERE code = 'venta_mostrador';

-- +goose Down
ALTER TABLE movement_reasons DROP COLUMN IF EXISTS requires_reference;
