-- +goose Up
-- =============================================================================
-- Migración 00002: Esquema de Identidad, Sedes, Sesiones y Auditoría
-- =============================================================================

-- 1. Catálogo de Roles
CREATE TABLE IF NOT EXISTS roles (
    id VARCHAR(32) PRIMARY KEY,
    description TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Siembra idempotente de roles base
INSERT INTO roles (id, description) VALUES
    ('dueño', 'Dueño con acceso total y administración global del negocio'),
    ('administrador', 'Administrativo de sede con control operativo y costos'),
    ('ventas', 'Vendedor con registro de salidas comerciales sin acceso a costos'),
    ('encargado_almacen', 'Encargado de patio/almacén con registro físico de movimientos sin costos')
ON CONFLICT (id) DO UPDATE SET description = EXCLUDED.description;

-- 2. Sedes Operativas (Paita principal, Chiclayo, Talara)
CREATE TABLE IF NOT EXISTS warehouses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(32) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    address TEXT NOT NULL,
    is_main BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Siembra idempotente de sedes canónicas acordadas
INSERT INTO warehouses (code, name, address, is_main, is_active) VALUES
    ('PAITA', 'Sede Principal Paita', 'Zona Industrial s/n, Paita, Piura', true, true),
    ('CHICLAYO', 'Sede Chiclayo', 'Av. Víctor Raúl Haya de la Torre, Chiclayo, Lambayeque', false, true),
    ('TALARA', 'Sede Talara', 'Av. F, Talara Alta, Pariñas, Talara, Piura', false, true)
ON CONFLICT (code) DO NOTHING;

-- 3. Usuarios del Sistema
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    full_name VARCHAR(150) NOT NULL,
    password_hash TEXT NOT NULL,
    role_id VARCHAR(32) NOT NULL REFERENCES roles(id),
    is_active BOOLEAN NOT NULL DEFAULT true,
    must_change_password BOOLEAN NOT NULL DEFAULT true,
    token_version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
CREATE INDEX IF NOT EXISTS idx_users_active_role ON users(id, is_active, role_id);

-- 4. Asignación de Usuarios a Sedes (Relación N:M)
CREATE TABLE IF NOT EXISTS user_warehouses (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, warehouse_id)
);

CREATE INDEX IF NOT EXISTS idx_user_warehouses_user_id ON user_warehouses(user_id);
CREATE INDEX IF NOT EXISTS idx_user_warehouses_warehouse_id ON user_warehouses(warehouse_id);

-- 5. Refresh Tokens Rotativos con Detección de Familias
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    family_id UUID NOT NULL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) UNIQUE NOT NULL,
    is_used BOOLEAN NOT NULL DEFAULT false,
    is_revoked BOOLEAN NOT NULL DEFAULT false,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_hash ON refresh_tokens(token_hash);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family ON refresh_tokens(family_id);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id);

-- 6. Registro Histórico Inmutable de Auditoría
CREATE TABLE IF NOT EXISTS audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    action VARCHAR(64) NOT NULL,
    actor_id UUID,
    actor_role VARCHAR(32),
    ip_address VARCHAR(45),
    user_agent TEXT,
    entity_type VARCHAR(64) NOT NULL,
    entity_id VARCHAR(64),
    warehouse_id UUID,
    old_data JSONB,
    new_data JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audit_log_created_at ON audit_log(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_log_actor ON audit_log(actor_id);
CREATE INDEX IF NOT EXISTS idx_audit_log_action ON audit_log(action);

-- Permisos estrictos para maderera_app sobre audit_log (inmutabilidad estricta)
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'maderera_app') THEN
        REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit_log FROM maderera_app;
        GRANT SELECT, INSERT ON TABLE audit_log TO maderera_app;
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE roles, warehouses, users, user_warehouses, refresh_tokens TO maderera_app;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS audit_log CASCADE;
DROP TABLE IF EXISTS refresh_tokens CASCADE;
DROP TABLE IF EXISTS user_warehouses CASCADE;
DROP TABLE IF EXISTS users CASCADE;
DROP TABLE IF EXISTS warehouses CASCADE;
DROP TABLE IF EXISTS roles CASCADE;
