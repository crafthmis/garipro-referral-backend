-- Updates a question with a stale-write check.
--   P0404 not_found           the question does not exist
--   P0403 not_owner           the caller is not the author and p_is_staff is false
--   P0409 question_archived   restore it first
--   P0409 question_published  unpublish it first (students may be answering it)
--   P0412 stale_write         p_expected_row_version differs from the stored one
-- NULL arguments keep the stored value. The row is locked so check and update cannot interleave.
CREATE OR REPLACE PROCEDURE public.spo_update_question(
    IN p_question_id integer,
    IN p_user_id integer,
    IN p_is_staff boolean,
    IN p_licence_category text,
    IN p_question_type text,
    IN p_name text,
    IN p_description text,
    IN p_data jsonb,
    IN p_metadata jsonb,
    IN p_expected_row_version text,
    OUT p_last_updated text,
    OUT p_row_version text
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_row     public.tbl_question%ROWTYPE;
    v_current text;
    v_now     timestamp without time zone := LOCALTIMESTAMP;
BEGIN
    SELECT * INTO v_row FROM public.tbl_question WHERE qst_id = p_question_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404', DETAIL = format('Question %s not found', p_question_id);
    END IF;
    IF v_row.author_id <> p_user_id AND NOT COALESCE(p_is_staff, FALSE) THEN
        RAISE EXCEPTION 'not_owner' USING ERRCODE = 'P0403';
    END IF;
    IF v_row.is_archived THEN
        RAISE EXCEPTION 'question_archived' USING ERRCODE = 'P0409';
    END IF;
    IF v_row.status = 'published' THEN
        RAISE EXCEPTION 'question_published' USING ERRCODE = 'P0409';
    END IF;

    v_current := ((extract(epoch FROM v_row.last_updated) * 1000000)::bigint)::text;
    IF p_expected_row_version IS NOT NULL AND p_expected_row_version <> '' AND p_expected_row_version <> v_current THEN
        RAISE EXCEPTION 'stale_write' USING ERRCODE = 'P0412';
    END IF;

    UPDATE public.tbl_question
    SET licence_category = COALESCE(p_licence_category, licence_category),
        question_type = COALESCE(p_question_type, question_type),
        name = COALESCE(p_name, name),
        description = COALESCE(p_description, description),
        data = COALESCE(p_data, data),
        metadata = COALESCE(p_metadata, metadata),
        updated_by = p_user_id,
        last_updated = v_now
    WHERE qst_id = p_question_id;

    p_last_updated := to_char(v_now, 'YYYY-MM-DD"T"HH24:MI:SS"Z"');
    p_row_version  := ((extract(epoch FROM v_now) * 1000000)::bigint)::text;
END;
$$;
