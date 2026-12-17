-- Deletes an unused question.
--   P0404 not_found        no such question
--   P0403 not_owner        only the author (or an admin, p_is_admin) may delete
--   P0409 question_in_use  it sits in an active test or has graded answers: archive it instead
CREATE OR REPLACE PROCEDURE public.spo_delete_question(
    IN p_question_id integer,
    IN p_user_id integer,
    IN p_is_admin boolean
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_author integer;
    v_usage  jsonb;
BEGIN
    SELECT author_id INTO v_author FROM public.tbl_question WHERE qst_id = p_question_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_author <> p_user_id AND NOT COALESCE(p_is_admin, FALSE) THEN
        RAISE EXCEPTION 'not_owner' USING ERRCODE = 'P0403';
    END IF;

    v_usage := public.fnc_get_question_usage(p_question_id);
    IF (v_usage->>'tests_count')::integer > 0 OR (v_usage->>'answers_count')::integer > 0 THEN
        RAISE EXCEPTION 'question_in_use' USING ERRCODE = 'P0409';
    END IF;

    DELETE FROM public.tbl_test_question WHERE qst_id = p_question_id;
    DELETE FROM public.tbl_question WHERE qst_id = p_question_id;
END;
$$;
