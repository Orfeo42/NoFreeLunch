-- +goose Up
CREATE TABLE IF NOT EXISTS numberings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    mark text NOT NULL,
    description text NOT NULL DEFAULT '',
    is_default boolean NOT NULL DEFAULT false,
    archived_at timestamptz,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT numberings_mark_key UNIQUE (mark),
    CONSTRAINT numberings_default_stays_active CHECK (NOT is_default OR archived_at IS NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS numberings_mark_ignoring_case ON numberings (lower(mark));

CREATE UNIQUE INDEX IF NOT EXISTS numberings_one_default ON numberings (is_default) WHERE is_default;

INSERT INTO numberings (mark, is_default)
SELECT seed.mark, seed.is_default
FROM (VALUES ('', true), ('E', false), ('bis', false)) AS seed (mark, is_default)
WHERE NOT EXISTS (SELECT 1 FROM numberings AS n WHERE lower(n.mark) = lower(seed.mark));

INSERT INTO numberings (mark, archived_at)
SELECT used.mark, now()
FROM (SELECT DISTINCT number_mark AS mark FROM invoices) AS used
WHERE NOT EXISTS (SELECT 1 FROM numberings AS n WHERE n.mark = used.mark)
ORDER BY used.mark;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_numbering;

ALTER TABLE invoices ADD CONSTRAINT invoices_numbering FOREIGN KEY (number_mark) REFERENCES numberings (mark);

-- +goose Down
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_numbering;
DROP TABLE IF EXISTS numberings;
