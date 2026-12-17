-- An application to become an instructor (public sign-up, or staff entering one). Every application
-- is kept; the latest decision of a person counts. email, phone, national_id_number and
-- licence_number are deterministic ciphertext (db.InitializeEncryption; the Go layer normalises the
-- national ID and the licence number first), so equality is compared on the ciphertext.
-- The school is EITHER an existing school (school_id) OR a proposal (new_school_*) that is created
-- only when the application is approved; after an approval of a proposal school_id names the school
-- that was created (or matched) and the proposal fields stay as applied.
-- linked_usr_id: the instructor account this application belongs to (set when the national ID
-- already has an instructor profile, or at approval).
CREATE TABLE IF NOT EXISTS public.tbl_instructor_application (
    app_id                     SERIAL PRIMARY KEY,
    first_name                 VARCHAR(100) NOT NULL,
    last_name                  VARCHAR(100) NOT NULL,
    email                      VARCHAR(500) NOT NULL,
    phone                      VARCHAR(500) NOT NULL,
    national_id_number         VARCHAR(500) NOT NULL,
    licence_number             VARCHAR(500) NOT NULL,
    school_id                  INTEGER NULL,
    new_school_name            VARCHAR(150) NULL,
    new_school_town            VARCHAR(100) NULL,
    new_school_county          VARCHAR(100) NULL,
    new_school_licence_number  VARCHAR(50) NULL,
    branch_text                VARCHAR(150) NULL,
    status                     VARCHAR(20) NOT NULL DEFAULT 'pending',
    decision_reason            VARCHAR(500) NULL,
    decided_by                 INTEGER NULL,
    decided_at                 TIMESTAMP WITHOUT TIME ZONE NULL,
    linked_usr_id              INTEGER NULL,
    date_created               TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated               TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_application_status ON public.tbl_instructor_application (status, date_created);
CREATE INDEX IF NOT EXISTS ix_instructor_application_national_id ON public.tbl_instructor_application (national_id_number);
CREATE INDEX IF NOT EXISTS ix_instructor_application_licence ON public.tbl_instructor_application (licence_number);
CREATE INDEX IF NOT EXISTS ix_instructor_application_linked ON public.tbl_instructor_application (linked_usr_id);
CREATE INDEX IF NOT EXISTS ix_instructor_application_school ON public.tbl_instructor_application (school_id);
