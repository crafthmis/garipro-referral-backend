-- One row per run of a test by a student. attempt_no counts that student's runs of that test (1, 2, ...).
-- timed_out is TRUE when the attempt was closed after its time limit plus grace.
CREATE TABLE IF NOT EXISTS public.tbl_test_attempt (
    tta_id             SERIAL PRIMARY KEY,
    usr_id             INTEGER NOT NULL,
    tst_id             INTEGER NOT NULL,
    attempt_no         INTEGER NOT NULL,
    status             VARCHAR(20) NOT NULL DEFAULT 'in_progress',
    started_at         TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at       TIMESTAMP WITHOUT TIME ZONE NULL,
    total_score        INTEGER NULL,
    total_questions    INTEGER NULL,
    questions_answered INTEGER NULL,
    passed             BOOLEAN NULL,
    timed_out          BOOLEAN NOT NULL DEFAULT FALSE,
    date_created       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_test_attempt_user_test_no UNIQUE (usr_id, tst_id, attempt_no)
);

-- One graded answer per question per attempt. answer_metadata holds {"selected_option_indices":[0,2]}.
-- raw_score is 0..100 for the question; is_correct is true only for the exact set of correct options.
CREATE TABLE IF NOT EXISTS public.tbl_student_answer (
    sta_id             SERIAL PRIMARY KEY,
    tta_id             INTEGER NOT NULL,
    usr_id             INTEGER NOT NULL,
    qst_id             INTEGER NOT NULL,
    tst_id             INTEGER NOT NULL,
    answer_metadata    JSONB NOT NULL DEFAULT '{}',
    is_correct         BOOLEAN NOT NULL DEFAULT FALSE,
    raw_score          NUMERIC(5,2) NOT NULL DEFAULT 0,
    time_spent_seconds INTEGER NULL,
    date_created       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated       TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_student_answer_attempt_question UNIQUE (tta_id, qst_id)
);
