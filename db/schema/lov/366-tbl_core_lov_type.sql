-- A list of values (LOV) type: a named list that an admin may edit, for example
-- identification_documents (the ID types) and application_documents (the uploads of a sign-up).
CREATE TABLE IF NOT EXISTS public.tbl_core_lov_type (
    lov_type_id   SERIAL PRIMARY KEY,
    name          VARCHAR(60) NOT NULL,
    description   VARCHAR(300) NULL,
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_core_lov_type_name ON public.tbl_core_lov_type (name);
