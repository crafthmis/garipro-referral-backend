-- The storage key of one application file, for the backend only (it turns the key into a presigned
-- link; the key is never sent to a client): a JSON array of 0 or 1 element {file_id, storage_key,
-- file_name}. p_usr_id NULL = staff (any application); a user id restricts to applications linked to
-- that instructor account, so another person's file answers empty.
CREATE OR REPLACE FUNCTION public.fnc_get_application_file(p_app_id INTEGER, p_file_id INTEGER, p_usr_id INTEGER)
RETURNS jsonb AS $$
    SELECT COALESCE(jsonb_agg(jsonb_build_object('file_id', f.file_id, 'storage_key', f.storage_key, 'file_name', f.file_name)), '[]'::jsonb)
    FROM public.tbl_instructor_application_file f
    JOIN public.tbl_instructor_application a ON a.app_id = f.app_id
    WHERE f.app_id = p_app_id AND f.file_id = p_file_id
      AND (p_usr_id IS NULL OR a.linked_usr_id = p_usr_id);
$$ LANGUAGE sql STABLE;
