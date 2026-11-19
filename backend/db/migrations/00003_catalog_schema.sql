-- +goose Up
-- =============================================================================
-- Migración 00003: Catálogo Extensible (Productos, Atributos, Variantes y Precios)
-- =============================================================================

-- 1. Tipos de Producto (product_types)
CREATE TABLE IF NOT EXISTS product_types (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    measure_profile VARCHAR(32) NOT NULL,
    price_unit VARCHAR(32) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_product_types_price_unit CHECK (price_unit IN ('pie_tablar', 'plancha')),
    CONSTRAINT chk_product_types_measure_profile CHECK (measure_profile IN ('pie_tablar', 'plancha', 'unidad'))
);

-- 2. Definiciones de Atributos Dinámicos por Tipo (attribute_definitions)
CREATE TABLE IF NOT EXISTS attribute_definitions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_type_id VARCHAR(64) NOT NULL REFERENCES product_types(id) ON DELETE RESTRICT,
    attribute_code VARCHAR(32) NOT NULL,
    name VARCHAR(100) NOT NULL,
    data_type VARCHAR(32) NOT NULL,
    is_required BOOLEAN NOT NULL DEFAULT true,
    options JSONB NOT NULL DEFAULT '[]'::jsonb,
    unit VARCHAR(32),
    canonical_unit VARCHAR(32),
    display_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_attribute_definitions_type_code UNIQUE (product_type_id, attribute_code),
    CONSTRAINT chk_attribute_definitions_data_type CHECK (data_type IN ('texto', 'numero', 'enum')),
    CONSTRAINT chk_attribute_definitions_unit CHECK (unit IS NULL OR data_type = 'numero'),
    CONSTRAINT chk_attribute_definitions_canonical_unit CHECK (data_type = 'numero' OR canonical_unit IS NULL),
    CONSTRAINT chk_attribute_definitions_numeric_unit CHECK (data_type <> 'numero' OR (canonical_unit IS NOT NULL AND unit IS NOT NULL)),
    CONSTRAINT chk_attribute_definitions_unit_allowed CHECK (unit IS NULL OR unit IN ('in', 'ft', 'mm', 'cm', 'm')),
    CONSTRAINT chk_attribute_definitions_canonical_unit_allowed CHECK (canonical_unit IS NULL OR canonical_unit IN ('in', 'ft', 'mm', 'cm', 'm')),
    CONSTRAINT chk_attribute_definitions_enum_options CHECK (data_type <> 'enum' OR (options IS NOT NULL AND jsonb_typeof(options) = 'array'))
);

CREATE INDEX IF NOT EXISTS idx_attribute_definitions_type ON attribute_definitions(product_type_id, display_order);

-- 3. Productos / Familias Comerciales (products)
CREATE TABLE IF NOT EXISTS products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_type_id VARCHAR(64) NOT NULL REFERENCES product_types(id) ON DELETE RESTRICT,
    code VARCHAR(32) UNIQUE NOT NULL,
    name VARCHAR(150) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_products_id_type UNIQUE (id, product_type_id)
);

CREATE INDEX IF NOT EXISTS idx_products_type ON products(product_type_id);
CREATE INDEX IF NOT EXISTS idx_products_code ON products(code);

-- 4. Variantes de Producto con Atributos y Clave Canónica Única (variants)
CREATE TABLE IF NOT EXISTS variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id UUID NOT NULL,
    product_type_id VARCHAR(64) NOT NULL,
    attributes JSONB NOT NULL DEFAULT '{}'::jsonb,
    canonical_key TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_variants_product FOREIGN KEY (product_id, product_type_id) REFERENCES products(id, product_type_id) ON DELETE RESTRICT,
    CONSTRAINT uq_variants_type_canonical_key UNIQUE (product_type_id, canonical_key),
    CONSTRAINT chk_variants_attributes_object CHECK (jsonb_typeof(attributes) = 'object'),
    CONSTRAINT chk_variants_canonical_key_not_empty CHECK (length(canonical_key) > 0)
);

CREATE INDEX IF NOT EXISTS idx_variants_product_id ON variants(product_id);
CREATE INDEX IF NOT EXISTS idx_variants_type_id ON variants(product_type_id);
CREATE INDEX IF NOT EXISTS idx_variants_attributes_gin ON variants USING gin (attributes);
CREATE INDEX IF NOT EXISTS idx_variants_canonical_key ON variants(canonical_key);

-- 5. Precios de Venta Históricos por Variante y Sede (variant_prices)
CREATE TABLE IF NOT EXISTS variant_prices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    variant_id UUID NOT NULL REFERENCES variants(id) ON DELETE RESTRICT,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    price_pen NUMERIC(12, 4) NOT NULL,
    valid_from TIMESTAMPTZ NOT NULL DEFAULT now(),
    valid_to TIMESTAMPTZ,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_variant_prices_positive CHECK (price_pen >= 0),
    CONSTRAINT chk_variant_prices_valid_dates CHECK (valid_to IS NULL OR valid_to > valid_from),
    CONSTRAINT ex_variant_prices_overlap EXCLUDE USING gist (
        variant_id WITH =,
        warehouse_id WITH =,
        tstzrange(valid_from, valid_to, '[)') WITH &&
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_variant_prices_current ON variant_prices(variant_id, warehouse_id) WHERE valid_to IS NULL;
CREATE INDEX IF NOT EXISTS idx_variant_prices_lookup ON variant_prices(variant_id, warehouse_id, valid_to);

-- Siembra idempotente de tipos base
INSERT INTO product_types (id, name, description, measure_profile, price_unit) VALUES
    ('tablon', 'Tablón', 'Madera aserrada por piezas en pulgadas y pies', 'pie_tablar', 'pie_tablar'),
    ('triplay', 'Triplay', 'Tableros y planchas de madera compensada', 'plancha', 'plancha')
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    measure_profile = EXCLUDED.measure_profile,
    price_unit = EXCLUDED.price_unit;

-- Siembra idempotente de atributos para tablón
INSERT INTO attribute_definitions (product_type_id, attribute_code, name, data_type, is_required, options, unit, canonical_unit, display_order) VALUES
    ('tablon', 'especie', 'Especie', 'texto', true, '[]'::jsonb, NULL, NULL, 1),
    ('tablon', 'calidad', 'Calidad', 'enum', true, '["comercial", "selecta"]'::jsonb, NULL, NULL, 2),
    ('tablon', 'espesor', 'Espesor', 'numero', true, '[]'::jsonb, 'in', 'in', 3),
    ('tablon', 'ancho', 'Ancho', 'numero', true, '[]'::jsonb, 'in', 'in', 4),
    ('tablon', 'largo', 'Largo', 'numero', true, '[]'::jsonb, 'ft', 'ft', 5)
ON CONFLICT (product_type_id, attribute_code) DO NOTHING;

-- Siembra idempotente de atributos para triplay
INSERT INTO attribute_definitions (product_type_id, attribute_code, name, data_type, is_required, options, unit, canonical_unit, display_order) VALUES
    ('triplay', 'tipo', 'Tipo de Tablero', 'texto', true, '[]'::jsonb, NULL, NULL, 1),
    ('triplay', 'marca', 'Marca', 'texto', true, '[]'::jsonb, NULL, NULL, 2),
    ('triplay', 'espesor_mm', 'Espesor (mm)', 'numero', true, '[]'::jsonb, 'mm', 'mm', 3),
    ('triplay', 'largo', 'Largo (m)', 'numero', true, '[]'::jsonb, 'm', 'm', 4),
    ('triplay', 'ancho', 'Ancho (m)', 'numero', true, '[]'::jsonb, 'm', 'm', 5),
    ('triplay', 'acabado', 'Acabado', 'texto', false, '[]'::jsonb, NULL, NULL, 6),
    ('triplay', 'presentacion', 'Presentación', 'texto', false, '[]'::jsonb, NULL, NULL, 7),
    ('triplay', 'descripcion', 'Descripción adicional', 'texto', false, '[]'::jsonb, NULL, NULL, 8)
ON CONFLICT (product_type_id, attribute_code) DO NOTHING;

-- Siembra idempotente de familias de productos base
INSERT INTO products (code, product_type_id, name, description) VALUES
    ('PROD-TABLON', 'tablon', 'Madera Aserrada Tablería', 'Madera aserrada para construcción y carpintería'),
    ('PROD-TRIPLAY', 'triplay', 'Planchas de Triplay', 'Planchas fenólicas y decorativas')
ON CONFLICT (code) DO NOTHING;

-- Permisos estrictos para el rol de aplicación maderera_app
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'maderera_app') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE product_types, attribute_definitions, products, variants, variant_prices TO maderera_app;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS variant_prices CASCADE;
DROP TABLE IF EXISTS variants CASCADE;
DROP TABLE IF EXISTS products CASCADE;
DROP TABLE IF EXISTS attribute_definitions CASCADE;
DROP TABLE IF EXISTS product_types CASCADE;
