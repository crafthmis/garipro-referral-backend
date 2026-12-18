-- Starts a purchase of one licence category for a student: a pending row at the student price in force today.
-- p_result = {"purchase_id": bigint, "amount": number}.
-- Errors: P0422 category_invalid (not an enabled licence_categories value), price_missing (no student_price);
-- P0409 already_purchased (a pending or paid purchase of the category exists).
-- R3: when an active, unexpired student invite matches the account phone (tbl_user.phone) and the category, the new
-- purchase gets referrer_usr_id (the inviting instructor), invite_id and school_id; no match leaves them NULL.
CREATE OR REPLACE PROCEDURE public.spo_purchase_start(
    IN p_user_id INTEGER,
    IN p_category_code VARCHAR,
    OUT p_result JSONB
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_amount NUMERIC;
    v_id BIGINT;
    v_inv public.tbl_student_invite%ROWTYPE;
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM public.tbl_core_lov l JOIN public.tbl_core_lov_type t ON t.lov_type_id = l.lov_type_id
        WHERE t.name = 'licence_categories' AND l.code = p_category_code AND l.enabled) THEN
        RAISE EXCEPTION 'category_invalid' USING ERRCODE = 'P0422';
    END IF;

    PERFORM pg_advisory_xact_lock(hashtext('purchase:' || p_user_id::text || ':' || p_category_code));

    IF EXISTS (SELECT 1 FROM public.tbl_purchase
               WHERE user_id = p_user_id AND category_code = p_category_code AND status IN ('pending', 'paid')) THEN
        RAISE EXCEPTION 'already_purchased' USING ERRCODE = 'P0409';
    END IF;

    v_amount := public.fnc_get_rate('student_price', CURRENT_DATE);
    IF v_amount IS NULL THEN RAISE EXCEPTION 'price_missing' USING ERRCODE = 'P0422'; END IF;

    SELECT i.* INTO v_inv
      FROM public.tbl_student_invite i
      JOIN public.tbl_user u ON u.phone = i.student_phone
     WHERE u.usr_id = p_user_id AND i.category_code = p_category_code
       AND i.status = 'active' AND i.expires_at > LOCALTIMESTAMP
     ORDER BY i.invite_id DESC LIMIT 1;

    BEGIN
        INSERT INTO public.tbl_purchase (user_id, category_code, amount, status, referrer_usr_id, invite_id, school_id,
            date_created, last_updated)
        VALUES (p_user_id, p_category_code, v_amount, 'pending', v_inv.instructor_usr_id, v_inv.invite_id, v_inv.school_id,
            CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
        RETURNING purchase_id INTO v_id;
    EXCEPTION WHEN unique_violation THEN
        RAISE EXCEPTION 'already_purchased' USING ERRCODE = 'P0409';
    END;

    p_result := jsonb_build_object('purchase_id', v_id, 'amount', v_amount);
END;
$$;
