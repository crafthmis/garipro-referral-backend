-- One value of a list of values. code is the stable key (lower case letters, digits and underscore,
-- at most 20 characters because it is stored as the file kind of an application file) and never
-- changes; name, description, enabled and metadata (type specific JSON) may be edited.
CREATE TABLE IF NOT EXISTS public.tbl_core_lov (
    lov_id        SERIAL PRIMARY KEY,
    lov_type_id   INTEGER NOT NULL,
    code          VARCHAR(20) NOT NULL,
    name          VARCHAR(100) NOT NULL,
    description   VARCHAR(300) NULL,
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_core_lov_type_code ON public.tbl_core_lov (lov_type_id, code);
