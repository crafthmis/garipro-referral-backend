-- A test is an ordered set of published questions for one licence category.
-- test_type: lesson_quiz (after a lesson; lesson_id points at the lesson in the course-content domain,
-- no FK here) or practice (a practice test unlocked by payment rules elsewhere).
-- time_limit_minutes NULL = untimed. pass_mark is a percentage 0..100.
CREATE TABLE IF NOT EXISTS public.tbl_test (
    tst_id             SERIAL PRIMARY KEY,
    created_by         INTEGER NOT NULL,
    licence_category   VARCHAR(20) NOT NULL,
    test_type          VARCHAR(20) NOT NULL DEFAULT 'practice',
    lesson_id          INTEGER NULL,
    title              VARCHAR(255) NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    time_limit_minutes INTEGER NULL,
    pass_mark          INTEGER NOT NULL DEFAULT 70,
    status             VARCHAR(20) NOT NULL DEFAULT 'draft',
    published_at       TIMESTAMP WITHOUT TIME ZONE NULL,
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    date_created       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS public.tbl_test_question (
    tst_id       INTEGER NOT NULL,
    qst_id       INTEGER NOT NULL,
    sort_order   INTEGER NOT NULL DEFAULT 0,
    date_created TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (tst_id, qst_id)
);
