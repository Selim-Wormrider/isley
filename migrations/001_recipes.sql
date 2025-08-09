-- Recipes core tables for Mycotrak (additive; does not alter Isley tables)

CREATE TABLE IF NOT EXISTS recipes (
  id            BIGSERIAL PRIMARY KEY,
  name          TEXT NOT NULL,
  category      TEXT NOT NULL DEFAULT 'substrate', -- substrate | grain | supplement | other
  notes         TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS recipe_versions (
  id                 BIGSERIAL PRIMARY KEY,
  recipe_id          BIGINT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
  version            TEXT NOT NULL,                 -- e.g. "v1", "2025-08-09", semver ok
  moisture_target_pct NUMERIC(5,2),                 -- e.g. 60.00
  notes              TEXT,
  created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (recipe_id, version)
);

-- Ingredients are stored in canonical SI units (grams/milliliters). Render in UI later.
CREATE TABLE IF NOT EXISTS recipe_ingredients (
  id                 BIGSERIAL PRIMARY KEY,
  recipe_version_id  BIGINT NOT NULL REFERENCES recipe_versions(id) ON DELETE CASCADE,
  name               TEXT NOT NULL,                 -- e.g. "Coco Coir", "Vermiculite", "Gypsum", "Popcorn"
  kind               TEXT NOT NULL DEFAULT 'component', -- component | additive | supplement
  qty_value_si       NUMERIC(12,4) NOT NULL,        -- amount in SI (g or mL/L)
  qty_unit_si        TEXT NOT NULL,                 -- 'g' | 'kg' | 'mL' | 'L'
  created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Optional helpers for units; UI can convert later.
CREATE TABLE IF NOT EXISTS units_si (
  unit TEXT PRIMARY KEY,          -- 'g','kg','mL','L'
  kind TEXT NOT NULL              -- 'mass' | 'volume'
);

INSERT INTO units_si(unit,kind) VALUES
('g','mass'),('kg','mass'),('mL','volume'),('L','volume')
ON CONFLICT DO NOTHING;

