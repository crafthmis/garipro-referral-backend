-- The ONE normalisation of a school or branch name: lower case, every run of punctuation or spaces
-- becomes a single space, trimmed. With p_strip_filler the words driving, school, ltd, limited and
-- the are also dropped; that key is used only to COMPARE (duplicate detection on propose), it is never
-- stored, so a name made only of filler words keeps its basic key.
CREATE OR REPLACE FUNCTION public.fnc_normalise_school_name(p_name TEXT, p_strip_filler BOOLEAN DEFAULT FALSE)
RETURNS TEXT AS $$
DECLARE
    v_key TEXT;
    v_stripped TEXT;
BEGIN
    v_key := btrim(regexp_replace(lower(COALESCE(p_name, '')), '[^[:alnum:]]+', ' ', 'g'));
    IF p_strip_filler THEN
        v_stripped := btrim(regexp_replace(regexp_replace(v_key, '\y(driving|school|ltd|limited|the)\y', ' ', 'g'), '\s+', ' ', 'g'));
        IF v_stripped <> '' THEN
            RETURN v_stripped;
        END IF;
    END IF;
    RETURN v_key;
END;
$$ LANGUAGE plpgsql IMMUTABLE;
