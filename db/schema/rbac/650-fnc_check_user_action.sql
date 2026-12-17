-- Does the user hold the permission through any of their roles? Gate 0: the user exists and is
-- enabled. Gate 2: a role of the user holds the permission (tbl_role_permission).
CREATE OR REPLACE FUNCTION public.fnc_check_user_action(p_user_id INTEGER, p_permission_name VARCHAR)
RETURNS BOOLEAN
LANGUAGE plpgsql
STABLE
AS $$
BEGIN
    IF p_user_id IS NULL OR p_permission_name IS NULL THEN
        RETURN FALSE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM public.tbl_user WHERE usr_id = p_user_id AND enabled) THEN
        RETURN FALSE;
    END IF;
    RETURN EXISTS (
        SELECT 1
        FROM public.tbl_user_role ur
        JOIN public.tbl_role_permission rp ON rp.role_id = ur.role_id
        JOIN public.tbl_permission p ON p.prm_id = rp.prm_id
        WHERE ur.usr_id = p_user_id AND p.name = p_permission_name
    );
END;
$$;
