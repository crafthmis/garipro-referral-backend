-- The live state of a user for the auth middleware: {usr_id, enabled, role} (role = tbl_user.role),
-- or NULL when the user does not exist.
CREATE OR REPLACE FUNCTION public.fnc_get_user_session_state(p_user_id INTEGER)
RETURNS JSONB
LANGUAGE sql
STABLE
AS $$
    SELECT jsonb_build_object('usr_id', u.usr_id, 'enabled', u.enabled, 'role', u.role)
    FROM public.tbl_user u
    WHERE u.usr_id = p_user_id;
$$;
