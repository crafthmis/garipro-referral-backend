-- Updates a draft or unpublished test (NULL keeps the stored value; p_clear_time_limit removes the limit).
--   P0404 not_found, P0409 test_published (unpublish first), P0412 stale_write
CREATE OR REPLACE PROCEDURE public.spo_update_test(
    IN p_test_id integer,
    IN p_title text,
    IN p_description text,
    IN p_time_limit_minutes integer,
    IN p_clear_time_limit boolean,
    IN p_pass_mark integer,
    IN p_expected_row_version text,
    OUT p_row_version text
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_row public.tbl_test%ROWTYPE;
    v_now timestamp without time zone := LOCALTIMESTAMP;
BEGIN
    SELECT * INTO v_row FROM public.tbl_test WHERE tst_id = p_test_id AND is_active FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_row.status = 'published' THEN
        RAISE EXCEPTION 'test_published' USING ERRCODE = 'P0409';
    END IF;
    IF p_expected_row_version IS NOT NULL AND p_expected_row_version <> ''
       AND p_expected_row_version <> ((extract(epoch FROM v_row.last_updated) * 1000000)::bigint)::text THEN
        RAISE EXCEPTION 'stale_write' USING ERRCODE = 'P0412';
    END IF;
    UPDATE public.tbl_test
    SET title = COALESCE(p_title, title),
        description = COALESCE(p_description, description),
        time_limit_minutes = CASE WHEN COALESCE(p_clear_time_limit, FALSE) THEN NULL
                                  ELSE COALESCE(p_time_limit_minutes, time_limit_minutes) END,
        pass_mark = COALESCE(p_pass_mark, pass_mark),
        last_updated = v_now
    WHERE tst_id = p_test_id;
    p_row_version := ((extract(epoch FROM v_now) * 1000000)::bigint)::text;
END;
$$;
