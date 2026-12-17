-- Question bank. One row per question, per licence category.
-- status: draft (being written), published (students can see it), unpublished (withdrawn).
-- author_id / author_role: who wrote it. The content creator publishes; instructors may write
-- questions later (stage R8), so author_role already allows 'instructor' but no route lets them yet.
-- author_id has no foreign key here: users live in the auth domain; add the FK in an auth 400 file.
CREATE TABLE IF NOT EXISTS public.tbl_question (
    qst_id           SERIAL PRIMARY KEY,
    author_id        INTEGER NOT NULL,
    author_role      VARCHAR(30) NOT NULL DEFAULT 'content_creator',
    licence_category VARCHAR(20) NOT NULL,
    question_type    VARCHAR(30) NOT NULL DEFAULT 'general',
    name             VARCHAR(255) NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    data             JSONB NOT NULL DEFAULT '{}',
    metadata         JSONB NOT NULL DEFAULT '{}',
    status           VARCHAR(20) NOT NULL DEFAULT 'draft',
    published_at     TIMESTAMP WITHOUT TIME ZONE NULL,
    published_by     INTEGER NULL,
    is_archived      BOOLEAN NOT NULL DEFAULT FALSE,
    archived_at      TIMESTAMP WITHOUT TIME ZONE NULL,
    archived_by      INTEGER NULL,
    updated_by       INTEGER NULL,
    date_created     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_updated     TIMESTAMP WITHOUT TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
