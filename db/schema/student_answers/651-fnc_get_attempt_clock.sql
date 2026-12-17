-- The clock and progress of one attempt, computed in SQL in whole seconds (never ISO strings:
-- started_at has no time zone). Returns JSON null (jsonb null, never SQL NULL) when the attempt is not this user's.
--   time_limit_seconds / remaining_seconds are null for an untimed test
--   expired      past the limit (the client should submit now)
--   hard_expired past limit + grace (no more answers are taken; submit closes it as timed out)
--   answered_qst_ids lets the client resume where the student stopped
CREATE OR REPLACE FUNCTION public.fnc_get_attempt_clock(p_tta_id integer, p_usr_id integer, p_grace_seconds integer)
RETURNS jsonb AS $$
DECLARE
    a       public.tbl_test_attempt%ROWTYPE;
    v_limit integer;
    v_el    integer;
BEGIN
    SELECT * INTO a FROM public.tbl_test_attempt WHERE tta_id = p_tta_id AND usr_id = p_usr_id;
    IF NOT FOUND THEN
        RETURN 'null'::jsonb;
    END IF;
    SELECT time_limit_minutes * 60 INTO v_limit FROM public.tbl_test WHERE tst_id = a.tst_id;
    v_el := GREATEST(0, floor(extract(epoch FROM (COALESCE(a.completed_at, LOCALTIMESTAMP) - a.started_at)))::integer);
    RETURN jsonb_build_object(
        'tta_id', a.tta_id,
        'tst_id', a.tst_id,
        'attempt_no', a.attempt_no,
        'status', a.status,
        'finished', a.status <> 'in_progress',
        'time_limit_seconds', v_limit,
        'elapsed_seconds', v_el,
        'remaining_seconds', CASE WHEN v_limit IS NULL THEN NULL ELSE GREATEST(0, v_limit - v_el) END,
        'expired', v_limit IS NOT NULL AND a.status = 'in_progress' AND v_el > v_limit,
        'hard_expired', v_limit IS NOT NULL AND a.status = 'in_progress' AND v_el > v_limit + GREATEST(COALESCE(p_grace_seconds, 0), 0),
        'answered_qst_ids', COALESCE((SELECT jsonb_agg(sa.qst_id ORDER BY sa.qst_id)
                                      FROM public.tbl_student_answer sa WHERE sa.tta_id = a.tta_id), '[]'::jsonb),
        'total_questions', (SELECT COUNT(*) FROM public.tbl_test_question tq WHERE tq.tst_id = a.tst_id),
        'total_score', a.total_score,
        'passed', a.passed,
        'timed_out', a.timed_out);
END;
$$ LANGUAGE plpgsql STABLE;
