DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_question_status') THEN
        ALTER TABLE public.tbl_question ADD CONSTRAINT chk_question_status
            CHECK (status IN ('draft', 'published', 'unpublished'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_question_licence_category') THEN
        ALTER TABLE public.tbl_question ADD CONSTRAINT chk_question_licence_category
            CHECK (licence_category IN ('A', 'A_TAXI', 'B1', 'B2', 'C'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_question_type') THEN
        ALTER TABLE public.tbl_question ADD CONSTRAINT chk_question_type
            CHECK (question_type IN ('general', 'sign'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_question_author_role') THEN
        ALTER TABLE public.tbl_question ADD CONSTRAINT chk_question_author_role
            CHECK (author_role IN ('content_creator', 'instructor', 'admin'));
    END IF;
END$$;

CREATE INDEX IF NOT EXISTS idx_question_author ON public.tbl_question(author_id);
CREATE INDEX IF NOT EXISTS idx_question_category_status ON public.tbl_question(licence_category, status);
CREATE INDEX IF NOT EXISTS idx_question_archived ON public.tbl_question(is_archived);
