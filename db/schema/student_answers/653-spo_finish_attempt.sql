-- Finishes an attempt (single shot) and grades it.
-- total_score = round(average raw_score over every question of the test; an unanswered one counts 0).
-- passed = total_score >= test.pass_mark. timed_out = the attempt is past its limit + grace; a timed-out
-- attempt may be finished with no answers (score 0), any other empty finish is refused.
--   P0404 attempt_not_found, P0409 attempt_finished / cannot_finish_empty
CREATE OR REPLACE PROCEDURE public.spo_finish_attempt(
    IN p_tta_id integer,
    IN p_usr_id integer,
    IN p_grace_seconds integer,
    OUT p_total_score integer,
    OUT p_total_questions integer,
    OUT p_questions_answered integer,
    OUT p_passed boolean,
    OUT p_timed_out boolean
)
LANGUAGE plpgsql
AS $$
DECLARE
    a        public.tbl_test_attempt%ROWTYPE;
    t        public.tbl_test%ROWTYPE;
    v_el     integer;
    v_sum    numeric;
BEGIN
    SELECT * INTO a FROM public.tbl_test_attempt WHERE tta_id = p_tta_id AND usr_id = p_usr_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'attempt_not_found' USING ERRCODE = 'P0404';
    END IF;
    IF a.status <> 'in_progress' THEN
        RAISE EXCEPTION 'attempt_finished' USING ERRCODE = 'P0409';
    END IF;
    SELECT * INTO t FROM public.tbl_test WHERE tst_id = a.tst_id;

    v_el := floor(extract(epoch FROM (LOCALTIMESTAMP - a.started_at)))::integer;
    p_timed_out := t.time_limit_minutes IS NOT NULL
                   AND v_el > t.time_limit_minutes * 60 + GREATEST(COALESCE(p_grace_seconds, 0), 0);

    SELECT COUNT(*) INTO p_total_questions FROM public.tbl_test_question WHERE tst_id = a.tst_id;
    SELECT COUNT(*), COALESCE(SUM(sa.raw_score), 0) INTO p_questions_answered, v_sum
    FROM public.tbl_student_answer sa
    JOIN public.tbl_test_question tq ON tq.tst_id = sa.tst_id AND tq.qst_id = sa.qst_id
    WHERE sa.tta_id = p_tta_id;

    IF p_questions_answered = 0 AND NOT p_timed_out THEN
        RAISE EXCEPTION 'cannot_finish_empty' USING ERRCODE = 'P0409';
    END IF;

    p_total_score := CASE WHEN p_total_questions = 0 THEN 0 ELSE ROUND(v_sum / p_total_questions)::integer END;
    p_passed := p_total_score >= t.pass_mark;

    UPDATE public.tbl_test_attempt
    SET status = 'completed', completed_at = LOCALTIMESTAMP, total_score = p_total_score,
        total_questions = p_total_questions, questions_answered = p_questions_answered,
        passed = p_passed, timed_out = p_timed_out, last_updated = LOCALTIMESTAMP
    WHERE tta_id = p_tta_id;
END;
$$;
