DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_test_attempt_status') THEN
        ALTER TABLE public.tbl_test_attempt ADD CONSTRAINT chk_test_attempt_status
            CHECK (status IN ('in_progress', 'completed', 'abandoned'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_test_attempt_test') THEN
        ALTER TABLE public.tbl_test_attempt ADD CONSTRAINT fk_test_attempt_test
            FOREIGN KEY (tst_id) REFERENCES public.tbl_test(tst_id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_student_answer_attempt') THEN
        ALTER TABLE public.tbl_student_answer ADD CONSTRAINT fk_student_answer_attempt
            FOREIGN KEY (tta_id) REFERENCES public.tbl_test_attempt(tta_id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_student_answer_question') THEN
        ALTER TABLE public.tbl_student_answer ADD CONSTRAINT fk_student_answer_question
            FOREIGN KEY (qst_id) REFERENCES public.tbl_question(qst_id) ON DELETE RESTRICT;
    END IF;
END$$;
-- usr_id has no FK: users live in the auth domain; add it in an auth 400 file.

CREATE INDEX IF NOT EXISTS idx_test_attempt_user_test ON public.tbl_test_attempt(usr_id, tst_id, attempt_no DESC);
CREATE INDEX IF NOT EXISTS idx_test_attempt_status ON public.tbl_test_attempt(status, started_at);
CREATE INDEX IF NOT EXISTS idx_student_answer_question ON public.tbl_student_answer(qst_id);
CREATE INDEX IF NOT EXISTS idx_student_answer_user ON public.tbl_student_answer(usr_id, tst_id);
