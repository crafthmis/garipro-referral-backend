-- School registry (stage R1, spec section 07). Public schema only: schools are shared by every user.
-- status: unverified (added by an instructor or admin, usable at once), verified (staff confirmed it),
-- merged (a duplicate folded into merged_into; never offered in search).
-- created_by / merged_into: users live in the auth domain, so created_by has no foreign key here;
-- merged_into is a self reference added in 400.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS public.tbl_school_registry (
    school_id        SERIAL PRIMARY KEY,
    name             VARCHAR(150) NOT NULL,
    normalised_name  VARCHAR(150) NOT NULL,
    town             VARCHAR(100) NOT NULL DEFAULT '',
    county           VARCHAR(100) NOT NULL,
    licence_number   VARCHAR(50) NULL,
    status           VARCHAR(20) NOT NULL DEFAULT 'unverified',
    merged_into      INTEGER NULL,
    created_by       INTEGER NOT NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_school_registry_name_trgm
    ON public.tbl_school_registry USING gin (normalised_name gin_trgm_ops);
