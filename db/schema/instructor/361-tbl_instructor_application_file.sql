-- A file of an application (kind id_front, id_back, licence or photo). Files are kept forever. The
-- database keeps only the storage key; the key never leaves the backend (links are presigned).
CREATE TABLE IF NOT EXISTS public.tbl_instructor_application_file (
    file_id       SERIAL PRIMARY KEY,
    app_id        INTEGER NOT NULL,
    kind          VARCHAR(20) NOT NULL,
    storage_key   VARCHAR(300) NOT NULL,
    file_name     VARCHAR(100) NOT NULL,
    mime_type     VARCHAR(50) NOT NULL,
    size_bytes    BIGINT NOT NULL,
    date_created  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated  TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_application_file_app ON public.tbl_instructor_application_file (app_id);
