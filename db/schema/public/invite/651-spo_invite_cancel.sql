-- The instructor cancels their own active invite (frees the phone). p_result = {ok, reason}; reason not_found
-- (unknown id or another instructor's invite) or not_active (used or already cancelled).
CREATE OR REPLACE PROCEDURE public.spo_invite_cancel(
    IN p_invite_id BIGINT,
    IN p_instructor_usr_id INTEGER,
    OUT p_result JSONB
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status VARCHAR;
BEGIN
    SELECT status INTO v_status FROM public.tbl_student_invite
     WHERE invite_id = p_invite_id AND instructor_usr_id = p_instructor_usr_id FOR UPDATE;
    IF NOT FOUND THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_found');
        RETURN;
    END IF;
    IF v_status <> 'active' THEN
        p_result := jsonb_build_object('ok', false, 'reason', 'not_active');
        RETURN;
    END IF;

    UPDATE public.tbl_student_invite
       SET status = 'cancelled', cancelled_at = LOCALTIMESTAMP, last_updated = CURRENT_TIMESTAMP
     WHERE invite_id = p_invite_id;

    CALL public.spo_audit_log_write('invite_cancel', p_instructor_usr_id, 'invite', p_invite_id::INTEGER,
        jsonb_build_object('invite_id', p_invite_id));

    p_result := jsonb_build_object('ok', true);
END;
$$;
