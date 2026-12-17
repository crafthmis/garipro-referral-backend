-- A student's attempts, newest first; p_tst_id NULL = every test. Reply {items, total, limit, offset}.
CREATE OR REPLACE FUNCTION public.fnc_get_my_attempts(p_usr_id integer, p_tst_id integer, p_limit integer, p_offset integer)
RETURNS jsonb AS $$
DECLARE
    v_limit  integer := LEAST(GREATEST(COALESCE(p_limit, 20), 1), 100);
    v_offset integer := GREATEST(COALESCE(p_offset, 0), 0);
BEGIN
    RETURN jsonb_build_object(
        'items', COALESCE((
            SELECT jsonb_agg(jsonb_build_object(
                'tta_id', x.tta_id, 'tst_id', x.tst_id, 'test_title', x.title, 'test_type', x.test_type,
                'licence_category', x.licence_category, 'attempt_no', x.attempt_no, 'status', x.status,
                'total_score', x.total_score, 'total_questions', x.total_questions,
                'questions_answered', x.questions_answered, 'passed', x.passed, 'timed_out', x.timed_out,
                'started_at', to_char(x.started_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                'completed_at', to_char(x.completed_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')) ORDER BY x.started_at DESC, x.tta_id DESC)
            FROM (SELECT a.*, t.title, t.test_type, t.licence_category
                  FROM public.tbl_test_attempt a JOIN public.tbl_test t ON t.tst_id = a.tst_id
                  WHERE a.usr_id = p_usr_id AND (p_tst_id IS NULL OR a.tst_id = p_tst_id)
                  ORDER BY a.started_at DESC, a.tta_id DESC LIMIT v_limit OFFSET v_offset) x), '[]'::jsonb),
        'total', (SELECT COUNT(*) FROM public.tbl_test_attempt a WHERE a.usr_id = p_usr_id AND (p_tst_id IS NULL OR a.tst_id = p_tst_id)),
        'limit', v_limit,
        'offset', v_offset);
END;
$$ LANGUAGE plpgsql STABLE;
