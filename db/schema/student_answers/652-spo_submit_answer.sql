-- Grades and stores one answer. answer_metadata is {"selected_option_indices":[0,2]} (0-based positions).
-- Grading (choice questions): right = correct options picked, wrong = incorrect options picked,
-- raw_score = 100 * max(0, right - wrong) / correct_total, is_correct = every correct option picked and
-- no wrong one; ticking every option scores 0. Out-of-range indices are ignored.
--   P0404 attempt_not_found, P0409 attempt_finished / time_expired / duplicate_answer,
--   P0422 question_not_in_test
CREATE OR REPLACE PROCEDURE public.spo_submit_answer(
    IN p_tta_id integer,
    IN p_usr_id integer,
    IN p_qst_id integer,
    IN p_answer_metadata jsonb,
    IN p_time_spent_seconds integer,
    IN p_grace_seconds integer,
    OUT out_is_correct boolean,
    OUT out_raw_score numeric,
    OUT out_answer_id integer
)
LANGUAGE plpgsql
AS $$
DECLARE
    a             public.tbl_test_attempt%ROWTYPE;
    v_limit       integer;
    v_el          integer;
    v_options     jsonb;
    v_picked      jsonb := COALESCE(p_answer_metadata->'selected_option_indices', '[]'::jsonb);
    v_correct     integer;
    v_right       integer;
    v_wrong       integer;
    v_option_cnt  integer;
    v_picked_cnt  integer;
BEGIN
    -- Same lock the finish procedure takes, so a submit and a finish never interleave.
    SELECT * INTO a FROM public.tbl_test_attempt WHERE tta_id = p_tta_id AND usr_id = p_usr_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'attempt_not_found' USING ERRCODE = 'P0404';
    END IF;
    IF a.status <> 'in_progress' THEN
        RAISE EXCEPTION 'attempt_finished' USING ERRCODE = 'P0409';
    END IF;

    SELECT time_limit_minutes * 60 INTO v_limit FROM public.tbl_test WHERE tst_id = a.tst_id;
    v_el := floor(extract(epoch FROM (LOCALTIMESTAMP - a.started_at)))::integer;
    IF v_limit IS NOT NULL AND v_el > v_limit + GREATEST(COALESCE(p_grace_seconds, 0), 0) THEN
        RAISE EXCEPTION 'time_expired' USING ERRCODE = 'P0409';
    END IF;

    IF NOT EXISTS (SELECT 1 FROM public.tbl_test_question WHERE tst_id = a.tst_id AND qst_id = p_qst_id) THEN
        RAISE EXCEPTION 'question_not_in_test' USING ERRCODE = 'P0422';
    END IF;
    IF EXISTS (SELECT 1 FROM public.tbl_student_answer WHERE tta_id = p_tta_id AND qst_id = p_qst_id) THEN
        RAISE EXCEPTION 'duplicate_answer' USING ERRCODE = 'P0409';
    END IF;

    SELECT COALESCE(data->'options', '[]'::jsonb) INTO v_options FROM public.tbl_question WHERE qst_id = p_qst_id;
    IF jsonb_typeof(v_picked) <> 'array' THEN
        v_picked := '[]'::jsonb;
    END IF;
    v_option_cnt := jsonb_array_length(v_options);

    SELECT COUNT(*) INTO v_correct
    FROM jsonb_array_elements(v_options) o WHERE (o->>'isCorrect') = 'true';

    SELECT COUNT(*) FILTER (WHERE (x.o->>'isCorrect') = 'true'),
           COUNT(*) FILTER (WHERE COALESCE(x.o->>'isCorrect', 'false') <> 'true')
    INTO v_right, v_wrong
    FROM jsonb_array_elements(v_options) WITH ORDINALITY AS x(o, pos)
    WHERE EXISTS (SELECT 1 FROM jsonb_array_elements(v_picked) p(val)
                  WHERE jsonb_typeof(p.val) = 'number' AND (p.val #>> '{}')::numeric = (x.pos - 1));

    v_picked_cnt := v_right + v_wrong;
    IF v_option_cnt > 0 AND v_picked_cnt >= v_option_cnt THEN
        out_raw_score := 0;
        out_is_correct := FALSE;
    ELSIF v_correct > 0 THEN
        out_raw_score := ROUND(100.0 * GREATEST(0, v_right - v_wrong) / v_correct, 2);
        out_is_correct := (v_right = v_correct AND v_wrong = 0);
    ELSE
        out_raw_score := 0;
        out_is_correct := FALSE;
    END IF;

    INSERT INTO public.tbl_student_answer(tta_id, usr_id, qst_id, tst_id, answer_metadata, is_correct, raw_score, time_spent_seconds)
    VALUES (p_tta_id, p_usr_id, p_qst_id, a.tst_id, COALESCE(p_answer_metadata, '{}'::jsonb), out_is_correct, out_raw_score, p_time_spent_seconds)
    RETURNING sta_id INTO out_answer_id;

    UPDATE public.tbl_test_attempt SET last_updated = LOCALTIMESTAMP WHERE tta_id = p_tta_id;
END;
$$;
