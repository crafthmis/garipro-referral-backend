-- Archives (p_archive true) or restores a question. Idempotent. An archived question is also
-- unpublished so students stop seeing it; restoring leaves it unpublished (publish again on purpose).
--   P0404 not_found, P0403 not_owner (not the author and p_is_staff false)
CREATE OR REPLACE PROCEDURE public.spo_archive_question(
    IN p_question_id integer,
    IN p_user_id integer,
    IN p_is_staff boolean,
    IN p_archive boolean
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_author  integer;
    v_archive boolean := COALESCE(p_archive, TRUE);
BEGIN
    SELECT author_id INTO v_author FROM public.tbl_question WHERE qst_id = p_question_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_author <> p_user_id AND NOT COALESCE(p_is_staff, FALSE) THEN
        RAISE EXCEPTION 'not_owner' USING ERRCODE = 'P0403';
    END IF;

    UPDATE public.tbl_question
    SET is_archived = v_archive,
        archived_at = CASE WHEN v_archive THEN LOCALTIMESTAMP ELSE NULL END,
        archived_by = CASE WHEN v_archive THEN p_user_id ELSE NULL END,
        status = CASE WHEN v_archive AND status = 'published' THEN 'unpublished' ELSE status END,
        updated_by = p_user_id,
        last_updated = LOCALTIMESTAMP
    WHERE qst_id = p_question_id
      AND is_archived IS DISTINCT FROM v_archive;
END;
$$;
