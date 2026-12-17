-- Creates a draft question and returns its id, stored timestamps and row_version
-- (microseconds of last_updated; send it back as expected_row_version on a save).
CREATE OR REPLACE PROCEDURE public.spo_create_question(
    IN p_author_id integer,
    IN p_author_role text,
    IN p_licence_category text,
    IN p_question_type text,
    IN p_name text,
    IN p_description text,
    IN p_data jsonb,
    IN p_metadata jsonb,
    OUT p_question_id integer,
    OUT p_date_created text,
    OUT p_last_updated text,
    OUT p_row_version text
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_now timestamp without time zone := LOCALTIMESTAMP;
BEGIN
    INSERT INTO public.tbl_question(
        author_id, author_role, licence_category, question_type, name, description,
        data, metadata, status, updated_by, date_created, last_updated)
    VALUES (
        p_author_id, COALESCE(NULLIF(p_author_role, ''), 'content_creator'), p_licence_category,
        COALESCE(NULLIF(p_question_type, ''), 'general'), COALESCE(p_name, ''), COALESCE(p_description, ''),
        COALESCE(p_data, '{}'::jsonb), COALESCE(p_metadata, '{}'::jsonb), 'draft', p_author_id, v_now, v_now)
    RETURNING qst_id INTO p_question_id;

    p_date_created := to_char(v_now, 'YYYY-MM-DD"T"HH24:MI:SS"Z"');
    p_last_updated := p_date_created;
    p_row_version  := ((extract(epoch FROM v_now) * 1000000)::bigint)::text;
END;
$$;
