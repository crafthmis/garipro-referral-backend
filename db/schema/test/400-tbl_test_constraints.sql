DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_test_status') THEN
        ALTER TABLE public.tbl_test ADD CONSTRAINT chk_test_status CHECK (status IN ('draft', 'published', 'unpublished'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_test_type') THEN
        ALTER TABLE public.tbl_test ADD CONSTRAINT chk_test_type CHECK (test_type IN ('lesson_quiz', 'practice'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_test_licence_category') THEN
        ALTER TABLE public.tbl_test ADD CONSTRAINT chk_test_licence_category CHECK (licence_category IN ('A', 'A_TAXI', 'B1', 'B2', 'C'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_test_pass_mark') THEN
        ALTER TABLE public.tbl_test ADD CONSTRAINT chk_test_pass_mark CHECK (pass_mark BETWEEN 0 AND 100);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_test_time_limit') THEN
        ALTER TABLE public.tbl_test ADD CONSTRAINT chk_test_time_limit CHECK (time_limit_minutes IS NULL OR time_limit_minutes BETWEEN 1 AND 600);
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_test_question_test') THEN
        ALTER TABLE public.tbl_test_question ADD CONSTRAINT fk_test_question_test
            FOREIGN KEY (tst_id) REFERENCES public.tbl_test(tst_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_test_question_question') THEN
        ALTER TABLE public.tbl_test_question ADD CONSTRAINT fk_test_question_question
            FOREIGN KEY (qst_id) REFERENCES public.tbl_question(qst_id) ON DELETE RESTRICT;
    END IF;
END$$;

CREATE INDEX IF NOT EXISTS idx_test_category_status ON public.tbl_test(licence_category, status);
CREATE INDEX IF NOT EXISTS idx_test_lesson ON public.tbl_test(lesson_id);
CREATE INDEX IF NOT EXISTS idx_test_question_qst ON public.tbl_test_question(qst_id);
