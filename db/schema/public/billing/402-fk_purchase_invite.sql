-- Foreign keys of the purchase invite columns (R3). Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_invite') THEN
        ALTER TABLE public.tbl_purchase ADD CONSTRAINT fk_purchase_invite
            FOREIGN KEY (invite_id) REFERENCES public.tbl_student_invite (invite_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_purchase_school') THEN
        ALTER TABLE public.tbl_purchase ADD CONSTRAINT fk_purchase_school
            FOREIGN KEY (school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
END $$;
