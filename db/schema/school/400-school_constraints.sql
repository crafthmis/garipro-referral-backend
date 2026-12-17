-- Constraints and unique indexes of the school registry. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_school_registry_status') THEN
        ALTER TABLE public.tbl_school_registry ADD CONSTRAINT chk_school_registry_status
            CHECK (status IN ('unverified', 'verified', 'merged'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_school_registry_merged_into') THEN
        ALTER TABLE public.tbl_school_registry ADD CONSTRAINT fk_school_registry_merged_into
            FOREIGN KEY (merged_into) REFERENCES public.tbl_school_registry (school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_school_registry_merge') THEN
        ALTER TABLE public.tbl_school_registry ADD CONSTRAINT chk_school_registry_merge
            CHECK ((status = 'merged') = (merged_into IS NOT NULL) AND merged_into IS DISTINCT FROM school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_school_branch_status') THEN
        ALTER TABLE public.tbl_school_branch ADD CONSTRAINT chk_school_branch_status
            CHECK (status IN ('unverified', 'verified', 'merged'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_school_branch_school') THEN
        ALTER TABLE public.tbl_school_branch ADD CONSTRAINT fk_school_branch_school
            FOREIGN KEY (school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_school_branch_merged_into') THEN
        ALTER TABLE public.tbl_school_branch ADD CONSTRAINT fk_school_branch_merged_into
            FOREIGN KEY (merged_into) REFERENCES public.tbl_school_branch (branch_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_school_branch_merge') THEN
        ALTER TABLE public.tbl_school_branch ADD CONSTRAINT chk_school_branch_merge
            CHECK ((status = 'merged') = (merged_into IS NOT NULL) AND merged_into IS DISTINCT FROM branch_id);
    END IF;
END $$;

-- One live school per normalised name and county; a merged school frees its name.
CREATE UNIQUE INDEX IF NOT EXISTS uq_school_registry_name_county
    ON public.tbl_school_registry (normalised_name, lower(county)) WHERE status <> 'merged';
CREATE UNIQUE INDEX IF NOT EXISTS uq_school_branch_name
    ON public.tbl_school_branch (school_id, normalised_name) WHERE status <> 'merged';
CREATE INDEX IF NOT EXISTS ix_school_branch_school ON public.tbl_school_branch (school_id);
CREATE INDEX IF NOT EXISTS ix_school_registry_status ON public.tbl_school_registry (status);
