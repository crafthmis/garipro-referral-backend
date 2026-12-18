-- Foreign keys, check and indexes of tbl_student_invite (R3). Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_invite_instructor') THEN
        ALTER TABLE public.tbl_student_invite ADD CONSTRAINT fk_invite_instructor
            FOREIGN KEY (instructor_usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_invite_school') THEN
        ALTER TABLE public.tbl_student_invite ADD CONSTRAINT fk_invite_school
            FOREIGN KEY (school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_invite_status') THEN
        ALTER TABLE public.tbl_student_invite ADD CONSTRAINT chk_invite_status
            CHECK (status IN ('active', 'used', 'cancelled'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS ix_invite_phone_category_status ON public.tbl_student_invite (student_phone, category_code, status);
CREATE INDEX IF NOT EXISTS ix_invite_instructor_created ON public.tbl_student_invite (instructor_usr_id, date_created DESC);
CREATE INDEX IF NOT EXISTS ix_invite_status ON public.tbl_student_invite (status);
