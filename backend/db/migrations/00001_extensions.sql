-- +goose Up
-- Extension btree_gist requerida para restricciones de exclusion e indices compuestos avanzados
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- +goose Down
DROP EXTENSION IF EXISTS btree_gist;
