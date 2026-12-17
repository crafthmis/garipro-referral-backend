-- Where a question is used: the active tests that hold it (with the graded answers each has) and the
-- total of graded answers for it. A question with either is "in use" and cannot be deleted.
CREATE OR REPLACE FUNCTION public.fnc_get_question_usage(p_question_id integer)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
AS $$
DECLARE
    v_tests   jsonb;
    v_answers integer;
BEGIN
    SELECT COUNT(*)::integer INTO v_answers FROM public.tbl_student_answer sa WHERE sa.qst_id = p_question_id;

    SELECT COALESCE(jsonb_agg(jsonb_build_object(
               'tst_id', t.tst_id,
               'title', t.title,
               'test_type', t.test_type,
               'status', t.status,
               'answers', (SELECT COUNT(*)::integer FROM public.tbl_student_answer sa
                           WHERE sa.qst_id = p_question_id AND sa.tst_id = t.tst_id)
           ) ORDER BY t.tst_id), '[]'::jsonb)
    INTO v_tests
    FROM public.tbl_test t
    WHERE t.is_active
      AND EXISTS (SELECT 1 FROM public.tbl_test_question tq WHERE tq.tst_id = t.tst_id AND tq.qst_id = p_question_id);

    RETURN jsonb_build_object('qst_id', p_question_id, 'tests_count', jsonb_array_length(v_tests),
                              'answers_count', v_answers, 'tests', v_tests);
END;
$$;
