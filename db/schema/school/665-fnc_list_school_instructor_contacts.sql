-- The contacts of every instructor profile (active or suspended) placed at a school, for the merge
-- notice: [{usr_id, email, phone}]. email and phone leave encrypted (decrypted by key name in Go).
CREATE OR REPLACE FUNCTION public.fnc_list_school_instructor_contacts(p_school_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(jsonb_build_object('usr_id', u.usr_id, 'email', u.email, 'phone', u.phone) ORDER BY u.usr_id), '[]'::jsonb)
    FROM public.tbl_instructor_profile p
    JOIN public.tbl_user u ON u.usr_id = p.usr_id
    WHERE p.school_id = p_school_id;
$$ LANGUAGE sql STABLE;
