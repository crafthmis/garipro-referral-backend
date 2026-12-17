-- Foreign key and checks of the lists of values. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_core_lov_type') THEN
        ALTER TABLE public.tbl_core_lov ADD CONSTRAINT fk_core_lov_type
            FOREIGN KEY (lov_type_id) REFERENCES public.tbl_core_lov_type (lov_type_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_core_lov_code') THEN
        ALTER TABLE public.tbl_core_lov ADD CONSTRAINT chk_core_lov_code CHECK (code ~ '^[a-z0-9_]{1,20}$');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_core_lov_metadata') THEN
        ALTER TABLE public.tbl_core_lov ADD CONSTRAINT chk_core_lov_metadata CHECK (jsonb_typeof(metadata) = 'object');
    END IF;
END $$;
