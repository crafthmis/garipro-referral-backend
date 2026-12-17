-- Adds a published question of the same licence category to a test that is not published.
-- p_sort_order NULL = after the last one. Adding the same question twice is idempotent.
--   P0404 not_found / question_not_found, P0409 test_published / question_not_published / category_mismatch
CREATE OR REPLACE PROCEDURE public.spo_add_question_to_test(
    IN p_test_id integer,
    IN p_question_id integer,
    IN p_sort_order integer
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_test public.tbl_test%ROWTYPE;
    v_q    public.tbl_question%ROWTYPE;
BEGIN
    SELECT * INTO v_test FROM public.tbl_test WHERE tst_id = p_test_id AND is_active FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_test.status = 'published' THEN
        RAISE EXCEPTION 'test_published' USING ERRCODE = 'P0409';
    END IF;
    SELECT * INTO v_q FROM public.tbl_question WHERE qst_id = p_question_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'question_not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_q.status <> 'published' OR v_q.is_archived THEN
        RAISE EXCEPTION 'question_not_published' USING ERRCODE = 'P0409';
    END IF;
    IF v_q.licence_category <> v_test.licence_category THEN
        RAISE EXCEPTION 'category_mismatch' USING ERRCODE = 'P0409';
    END IF;

    INSERT INTO public.tbl_test_question(tst_id, qst_id, sort_order)
    VALUES (p_test_id, p_question_id,
            COALESCE(p_sort_order, (SELECT COALESCE(MAX(sort_order), 0) + 10 FROM public.tbl_test_question WHERE tst_id = p_test_id)))
    ON CONFLICT (tst_id, qst_id) DO UPDATE
    SET sort_order = COALESCE(p_sort_order, public.tbl_test_question.sort_order), last_updated = LOCALTIMESTAMP;

    UPDATE public.tbl_test SET last_updated = LOCALTIMESTAMP WHERE tst_id = p_test_id;
END;
$$;
