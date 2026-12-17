-- Gives a user a role by name (idempotent). P0404 user_not_found, P0404 role_not_found.
CREATE OR REPLACE PROCEDURE public.spo_rbac_assign_role_to_user(IN p_user_id INTEGER, IN p_role_name VARCHAR)
LANGUAGE plpgsql
AS $$
DECLARE
    v_role_id INTEGER;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.tbl_user WHERE usr_id = p_user_id) THEN
        RAISE EXCEPTION 'user_not_found' USING ERRCODE = 'P0404';
    END IF;
    SELECT role_id INTO v_role_id FROM public.tbl_role WHERE name = p_role_name;
    IF v_role_id IS NULL THEN
        RAISE EXCEPTION 'role_not_found' USING ERRCODE = 'P0404';
    END IF;
    INSERT INTO public.tbl_user_role (usr_id, role_id) VALUES (p_user_id, v_role_id)
    ON CONFLICT (usr_id, role_id) DO NOTHING;
END;
$$;
