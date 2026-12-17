-- Publishes or unpublishes a question (the content creator's job; the route enforces the role).
--   draft or unpublished -> published ; published -> unpublished ; anything else P0409 invalid_transition
--   P0404 not_found, P0409 question_archived (cannot publish an archived question)
-- Publishing re-checks that the question still has a correct option, as a safety net behind Go validation.
CREATE OR REPLACE PROCEDURE public.spo_set_question_status(
    IN p_question_id integer,
    IN p_user_id integer,
    IN p_status text
)
LANGUAGE plpgsql
AS $$
DECLARE
    v_row public.tbl_question%ROWTYPE;
BEGIN
    IF p_status NOT IN ('published', 'unpublished') THEN
        RAISE EXCEPTION 'invalid_status' USING ERRCODE = '22023';
    END IF;
    SELECT * INTO v_row FROM public.tbl_question WHERE qst_id = p_question_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'not_found' USING ERRCODE = 'P0404';
    END IF;
    IF v_row.is_archived THEN
        RAISE EXCEPTION 'question_archived' USING ERRCODE = 'P0409';
    END IF;
    IF p_status = 'published' AND v_row.status = 'published' THEN
        RAISE EXCEPTION 'invalid_transition' USING ERRCODE = 'P0409';
    END IF;
    IF p_status = 'unpublished' AND v_row.status <> 'published' THEN
        RAISE EXCEPTION 'invalid_transition' USING ERRCODE = 'P0409';
    END IF;
    IF p_status = 'published' AND NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(COALESCE(v_row.data->'options', '[]'::jsonb)) o
        WHERE (o->>'isCorrect') = 'true') THEN
        RAISE EXCEPTION 'no_correct_option' USING ERRCODE = '22023';
    END IF;

    UPDATE public.tbl_question
    SET status = p_status,
        published_at = CASE WHEN p_status = 'published' THEN LOCALTIMESTAMP ELSE published_at END,
        published_by = CASE WHEN p_status = 'published' THEN p_user_id ELSE published_by END,
        updated_by = p_user_id,
        last_updated = LOCALTIMESTAMP
    WHERE qst_id = p_question_id;
END;
$$;
