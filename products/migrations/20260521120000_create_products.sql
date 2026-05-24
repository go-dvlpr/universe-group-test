-- +goose Up
CREATE TABLE products (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    price NUMERIC(19,4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT products_name_unique UNIQUE (name),
    CONSTRAINT products_name_length CHECK (char_length(name) BETWEEN 2 AND 120),
    CONSTRAINT products_description_length CHECK (char_length(description) BETWEEN 10 AND 2000),
    CONSTRAINT products_price_range CHECK (price >= 0.0001 AND price <= 999999999.9999)
);

CREATE INDEX products_created_at_id_idx ON products (created_at DESC, id DESC);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_products_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER products_set_updated_at
BEFORE UPDATE ON products
FOR EACH ROW
EXECUTE FUNCTION set_products_updated_at();

-- +goose Down
DROP TRIGGER IF EXISTS products_set_updated_at ON products;
DROP FUNCTION IF EXISTS set_products_updated_at();
DROP TABLE IF EXISTS products;
