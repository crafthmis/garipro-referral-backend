-- Student invites (R3). One instructor invites one student for one licence category. Only the SHA-256 hash of the
-- code is stored. student_phone is deterministic ciphertext. status is active, used or cancelled; "expired" is derived
-- at read time (an active row past expires_at). purchase_id / used_at are set when the purchase is paid.
CREATE TABLE IF NOT EXISTS public.tbl_student_invite (
    invite_id          SERIAL PRIMARY KEY,
    code_hash          VARCHAR(64)  NOT NULL UNIQUE,
    instructor_usr_id  INTEGER      NOT NULL,
    school_id          INTEGER      NOT NULL,
    student_name       VARCHAR(100) NOT NULL,
    student_phone      VARCHAR(500) NOT NULL,
    category_code      VARCHAR(50)  NOT NULL,
    status             VARCHAR(20)  NOT NULL DEFAULT 'active',
    expires_at         TIMESTAMP WITHOUT TIME ZONE NOT NULL,
    used_at            TIMESTAMP WITHOUT TIME ZONE NULL,
    purchase_id        BIGINT       NULL,
    cancelled_at       TIMESTAMP WITHOUT TIME ZONE NULL,
    date_created       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
