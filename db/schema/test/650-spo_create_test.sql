-- Creates a draft test. p_lesson_id is required for lesson_quiz and must be NULL for practice.
CREATE OR REPLACE PROCEDURE public.spo_create_test(
    IN p_created_by integer,
    IN p_licence_category text,
    IN p_test_type text,
    IN p_lesson_id integer,
    IN p_title text,
    IN p_description text,
    IN p_time_limit_minutes integer,
    IN p_pass_mark integer,
    OUT p_test_id integer,
    OUT p_row_version text
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_now timestamp without time zone := LOCALTIMESTAMP;
BEGIN
    IF p_test_type = 'lesson_quiz' AND p_lesson_id IS NULL THEN
        RAISE EXCEPTION 'lesson_required' USING ERRCODE = '22023';
    END IF;
    IF p_test_type = 'practice' AND p_lesson_id IS NOT NULL THEN
        RAISE EXCEPTION 'lesson_not_allowed' USING ERRCODE = '22023';
    END IF;
    INSERT INTO public.tbl_test(created_by, licence_category, test_type, lesson_id, title, description,
                                time_limit_minutes, pass_mark, date_created, last_updated)
    VALUES (p_created_by, p_licence_category, p_test_type, p_lesson_id, p_title, COALESCE(p_description, ''),
            p_time_limit_minutes, COALESCE(p_pass_mark, 70), v_now, v_now)
    RETURNING tst_id INTO p_test_id;
    p_row_version := ((extract(epoch FROM v_now) * 1000000)::bigint)::text;
END;
$$;
