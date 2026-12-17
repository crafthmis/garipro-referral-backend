-- Foreign keys and unique constraints of the RBAC tables. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_role_permission_role') THEN
        ALTER TABLE public.tbl_role_permission ADD CONSTRAINT fk_role_permission_role
            FOREIGN KEY (role_id) REFERENCES public.tbl_role (role_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_role_permission_permission') THEN
        ALTER TABLE public.tbl_role_permission ADD CONSTRAINT fk_role_permission_permission
            FOREIGN KEY (prm_id) REFERENCES public.tbl_permission (prm_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_role_permission') THEN
        ALTER TABLE public.tbl_role_permission ADD CONSTRAINT uq_role_permission UNIQUE (role_id, prm_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_role_user') THEN
        ALTER TABLE public.tbl_user_role ADD CONSTRAINT fk_user_role_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_user_role_role') THEN
        ALTER TABLE public.tbl_user_role ADD CONSTRAINT fk_user_role_role
            FOREIGN KEY (role_id) REFERENCES public.tbl_role (role_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_user_role') THEN
        ALTER TABLE public.tbl_user_role ADD CONSTRAINT uq_user_role UNIQUE (usr_id, role_id);
    END IF;
END $$;
