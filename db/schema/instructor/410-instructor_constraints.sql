-- Foreign keys, checks and unique indexes of the instructor domain. Idempotent.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_school') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT fk_instructor_application_school
            FOREIGN KEY (school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_decided_by') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT fk_instructor_application_decided_by
            FOREIGN KEY (decided_by) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_linked_user') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT fk_instructor_application_linked_user
            FOREIGN KEY (linked_usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_application_status') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT chk_instructor_application_status
            CHECK (status IN ('pending', 'approved', 'rejected'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_application_school') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT chk_instructor_application_school
            CHECK (school_id IS NOT NULL OR (new_school_name IS NOT NULL AND new_school_county IS NOT NULL));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_application_decision') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT chk_instructor_application_decision
            CHECK ((status = 'pending') = (decided_by IS NULL AND decided_at IS NULL));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_file_app') THEN
        ALTER TABLE public.tbl_instructor_application_file ADD CONSTRAINT fk_instructor_application_file_app
            FOREIGN KEY (app_id) REFERENCES public.tbl_instructor_application (app_id);
    END IF;
    -- The kinds of file are the codes of the application_documents list (db/schema/lov), checked by the
    -- procedures; the old fixed CHECK is dropped (permission given 2026-12-17).
    ALTER TABLE public.tbl_instructor_application_file DROP CONSTRAINT IF EXISTS chk_instructor_application_file_kind;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_instructor_application_file_kind') THEN
        ALTER TABLE public.tbl_instructor_application_file ADD CONSTRAINT uq_instructor_application_file_kind
            UNIQUE (app_id, kind);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_edit_app') THEN
        ALTER TABLE public.tbl_instructor_application_edit ADD CONSTRAINT fk_instructor_application_edit_app
            FOREIGN KEY (app_id) REFERENCES public.tbl_instructor_application (app_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_edit_user') THEN
        ALTER TABLE public.tbl_instructor_application_edit ADD CONSTRAINT fk_instructor_application_edit_user
            FOREIGN KEY (edited_by) REFERENCES public.tbl_user (usr_id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_profile_user') THEN
        ALTER TABLE public.tbl_instructor_profile ADD CONSTRAINT fk_instructor_profile_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_profile_school') THEN
        ALTER TABLE public.tbl_instructor_profile ADD CONSTRAINT fk_instructor_profile_school
            FOREIGN KEY (school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_profile_status') THEN
        ALTER TABLE public.tbl_instructor_profile ADD CONSTRAINT chk_instructor_profile_status
            CHECK (status IN ('active', 'suspended'));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_status_event_user') THEN
        ALTER TABLE public.tbl_instructor_status_event ADD CONSTRAINT fk_instructor_status_event_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_status_event_actor') THEN
        ALTER TABLE public.tbl_instructor_status_event ADD CONSTRAINT fk_instructor_status_event_actor
            FOREIGN KEY (acted_by) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_instructor_status_event_action') THEN
        ALTER TABLE public.tbl_instructor_status_event ADD CONSTRAINT chk_instructor_status_event_action
            CHECK (action IN ('suspend', 'reinstate'));
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_placement_change_user') THEN
        ALTER TABLE public.tbl_instructor_placement_change ADD CONSTRAINT fk_instructor_placement_change_user
            FOREIGN KEY (usr_id) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_placement_change_actor') THEN
        ALTER TABLE public.tbl_instructor_placement_change ADD CONSTRAINT fk_instructor_placement_change_actor
            FOREIGN KEY (changed_by) REFERENCES public.tbl_user (usr_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_placement_change_old_school') THEN
        ALTER TABLE public.tbl_instructor_placement_change ADD CONSTRAINT fk_instructor_placement_change_old_school
            FOREIGN KEY (old_school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_placement_change_new_school') THEN
        ALTER TABLE public.tbl_instructor_placement_change ADD CONSTRAINT fk_instructor_placement_change_new_school
            FOREIGN KEY (new_school_id) REFERENCES public.tbl_school_registry (school_id);
    END IF;
END $$;

-- One profile per account, one per national ID, one per licence number (ciphertext compare).
CREATE UNIQUE INDEX IF NOT EXISTS uq_instructor_profile_user ON public.tbl_instructor_profile (usr_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_instructor_profile_national_id ON public.tbl_instructor_profile (national_id_number);
CREATE UNIQUE INDEX IF NOT EXISTS uq_instructor_profile_licence ON public.tbl_instructor_profile (licence_number);
