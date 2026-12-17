-- Starts a run of a published test, or hands back the open one (resume).
--   P0404 test_not_found (also an unpublished or inactive test)
-- A finished latest attempt is returned unchanged unless p_retake is true, then a new attempt starts.
CREATE OR REPLACE PROCEDURE public.spo_start_attempt(
    IN p_usr_id integer,
    IN p_tst_id integer,
    IN p_retake boolean,
    OUT p_attempt_id integer,
    OUT p_attempt_status text,
    OUT p_attempt_no integer
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_last_id     integer;
    v_last_no     integer;
    v_last_status text;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.tbl_test WHERE tst_id = p_tst_id AND is_active AND status = 'published') THEN
        RAISE EXCEPTION 'test_not_found' USING ERRCODE = 'P0404';
    END IF;

    -- Serialise two taps of "Start" for the same student and test.
    PERFORM pg_advisory_xact_lock(p_usr_id, p_tst_id);

    SELECT tta_id, attempt_no, status INTO v_last_id, v_last_no, v_last_status
    FROM public.tbl_test_attempt
    WHERE usr_id = p_usr_id AND tst_id = p_tst_id
    ORDER BY attempt_no DESC LIMIT 1;

    IF v_last_status = 'in_progress' OR (v_last_status = 'completed' AND NOT COALESCE(p_retake, FALSE)) THEN
        p_attempt_id := v_last_id;
        p_attempt_status := v_last_status;
        p_attempt_no := v_last_no;
        RETURN;
    END IF;

    p_attempt_no := COALESCE(v_last_no, 0) + 1;
    INSERT INTO public.tbl_test_attempt(usr_id, tst_id, attempt_no, status, started_at)
    VALUES (p_usr_id, p_tst_id, p_attempt_no, 'in_progress', LOCALTIMESTAMP)
    RETURNING tta_id INTO p_attempt_id;
    p_attempt_status := 'in_progress';
END;
$$;
