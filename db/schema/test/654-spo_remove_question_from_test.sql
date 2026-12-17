-- Removes a question from a test that is not published and has no graded answers.
--   P0404 not_found, P0409 test_published / test_has_answers
CREATE OR REPLACE PROCEDURE public.spo_remove_question_from_test(
    IN p_test_id integer,
    IN p_question_id integer
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status text;
BEGIN
    SELECT status INTO v_status FROM public.tbl_test WHERE tst_id = p_test_id AND is_active FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_status = 'published' THEN
        RAISE EXCEPTION 'test_published' USING ERRCODE = 'P0409';
    END IF;
    IF EXISTS (SELECT 1 FROM public.tbl_student_answer WHERE tst_id = p_test_id AND qst_id = p_question_id) THEN
        RAISE EXCEPTION 'test_has_answers' USING ERRCODE = 'P0409';
    END IF;
    DELETE FROM public.tbl_test_question WHERE tst_id = p_test_id AND qst_id = p_question_id;
    UPDATE public.tbl_test SET last_updated = LOCALTIMESTAMP WHERE tst_id = p_test_id;
END;
$$;
