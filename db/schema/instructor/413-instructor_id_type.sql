-- The ID type of an application and of a profile (a value of the identification_documents list,
-- tbl_core_lov). national_id_number keeps its name and holds the number of whatever ID type is used.
-- Existing rows were all national IDs: they are backfilled when that value exists (it is seeded by
-- lov/851, which backfills again). Additive and idempotent.
ALTER TABLE public.tbl_instructor_application ADD COLUMN IF NOT EXISTS id_type_id INTEGER NULL;
ALTER TABLE public.tbl_instructor_profile ADD COLUMN IF NOT EXISTS id_type_id INTEGER NULL;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_application_id_type') THEN
        ALTER TABLE public.tbl_instructor_application ADD CONSTRAINT fk_instructor_application_id_type
            FOREIGN KEY (id_type_id) REFERENCES public.tbl_core_lov (lov_id);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_instructor_profile_id_type') THEN
        ALTER TABLE public.tbl_instructor_profile ADD CONSTRAINT fk_instructor_profile_id_type
            FOREIGN KEY (id_type_id) REFERENCES public.tbl_core_lov (lov_id);
    END IF;
END $$;

UPDATE public.tbl_instructor_application
   SET id_type_id = (SELECT l.lov_id FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
                     WHERE t.name = 'identification_documents' AND l.code = 'national_id')
 WHERE id_type_id IS NULL;
UPDATE public.tbl_instructor_profile
   SET id_type_id = (SELECT l.lov_id FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
                     WHERE t.name = 'identification_documents' AND l.code = 'national_id')
 WHERE id_type_id IS NULL;
