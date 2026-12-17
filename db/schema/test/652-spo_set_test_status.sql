-- Publishes or unpublishes a test.
-- Publish needs at least one question and every question published and not archived
-- (P0409 test_empty / test_has_unpublished_questions). Unpublish keeps attempts and answers.
CREATE OR REPLACE PROCEDURE public.spo_set_test_status(
    IN p_test_id integer,
    IN p_status text
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_status text;
BEGIN
    IF p_status NOT IN ('published', 'unpublished') THEN
        RAISE EXCEPTION 'invalid_status' USING ERRCODE = '22023';
    END IF;
    SELECT status INTO v_status FROM public.tbl_test WHERE tst_id = p_test_id AND is_active FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF (p_status = 'published' AND v_status = 'published') OR (p_status = 'unpublished' AND v_status <> 'published') THEN
        RAISE EXCEPTION 'invalid_transition' USING ERRCODE = 'P0409';
    END IF;
    IF p_status = 'published' THEN
        IF NOT EXISTS (SELECT 1 FROM public.tbl_test_question WHERE tst_id = p_test_id) THEN
            RAISE EXCEPTION 'test_empty' USING ERRCODE = 'P0409';
        END IF;
        IF EXISTS (SELECT 1 FROM public.tbl_test_question tq JOIN public.tbl_question q ON q.qst_id = tq.qst_id
                   WHERE tq.tst_id = p_test_id AND (q.status <> 'published' OR q.is_archived)) THEN
            RAISE EXCEPTION 'test_has_unpublished_questions' USING ERRCODE = 'P0409';
        END IF;
    END IF;
    UPDATE public.tbl_test
    SET status = p_status,
        published_at = CASE WHEN p_status = 'published' THEN LOCALTIMESTAMP ELSE published_at END,
        last_updated = LOCALTIMESTAMP
    WHERE tst_id = p_test_id;
END;
$$;
