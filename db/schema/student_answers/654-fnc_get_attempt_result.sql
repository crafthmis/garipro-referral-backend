-- The result of an attempt and, once it is finished, the question-by-question review
-- (the options with isCorrect, what the student picked, the explanation). JSON null when the
-- attempt is not this user's. An attempt still in progress returns the summary only, no review.
CREATE OR REPLACE FUNCTION public.fnc_get_attempt_result(p_tta_id integer, p_usr_id integer)
RETURNS jsonb AS $$
DECLARE
    a public.tbl_test_attempt%ROWTYPE;
    t public.tbl_test%ROWTYPE;
BEGIN
    SELECT * INTO a FROM public.tbl_test_attempt WHERE tta_id = p_tta_id AND usr_id = p_usr_id;
    IF NOT FOUND THEN
        RETURN 'null'::jsonb;
    END IF;
    SELECT * INTO t FROM public.tbl_test WHERE tst_id = a.tst_id;
    RETURN jsonb_build_object(
        'tta_id', a.tta_id,
        'tst_id', a.tst_id,
        'test_title', t.title,
        'test_type', t.test_type,
        'licence_category', t.licence_category,
        'attempt_no', a.attempt_no,
        'status', a.status,
        'pass_mark', t.pass_mark,
        'total_score', a.total_score,
        'total_questions', a.total_questions,
        'questions_answered', a.questions_answered,
        'passed', a.passed,
        'timed_out', a.timed_out,
        'started_at', to_char(a.started_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'completed_at', to_char(a.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
        'review', CASE WHEN a.status = 'in_progress' THEN '[]'::jsonb ELSE COALESCE((
            SELECT jsonb_agg(jsonb_build_object(
                'qst_id', q.qst_id,
                'name', q.name,
                'question_type', q.question_type,
                'data', q.data,
                'answered', sa.sta_id IS NOT NULL,
                'selected_option_indices', COALESCE(sa.answer_metadata->'selected_option_indices', '[]'::jsonb),
                'is_correct', COALESCE(sa.is_correct, FALSE),
                'raw_score', COALESCE(sa.raw_score, 0)) ORDER BY tq.sort_order, q.qst_id)
            FROM public.tbl_test_question tq
            JOIN public.tbl_question q ON q.qst_id = tq.qst_id
            LEFT JOIN public.tbl_student_answer sa ON sa.tta_id = a.tta_id AND sa.qst_id = q.qst_id
            WHERE tq.tst_id = a.tst_id), '[]'::jsonb) END);
END;
$$ LANGUAGE plpgsql STABLE;
