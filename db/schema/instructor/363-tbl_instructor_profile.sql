-- The profile of an approved instructor (one per user account). national_id_number and
-- licence_number are deterministic ciphertext and unique (410): one person = one profile, one
-- licence = one person. school_id is the school the instructor teaches at, branch_text an optional
-- free-text branch. status is active or suspended (a suspended instructor cannot sign in:
-- tbl_user.enabled is switched off at the same time).
CREATE TABLE IF NOT EXISTS public.tbl_instructor_profile (
    ins_id              SERIAL PRIMARY KEY,
    usr_id              INTEGER NOT NULL,
    national_id_number  VARCHAR(500) NOT NULL,
    licence_number      VARCHAR(500) NOT NULL,
    school_id           INTEGER NOT NULL,
    branch_text         VARCHAR(150) NULL,
    status              VARCHAR(20) NOT NULL DEFAULT 'active',
    date_created        TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated        TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS ix_instructor_profile_school ON public.tbl_instructor_profile (school_id);
CREATE INDEX IF NOT EXISTS ix_instructor_profile_status ON public.tbl_instructor_profile (status);
