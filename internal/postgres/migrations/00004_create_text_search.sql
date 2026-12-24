-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION contains_all_words(document text, words text) RETURNS boolean
    LANGUAGE plpgsql STABLE PARALLEL SAFE
    AS $$
DECLARE
    plain text := lower(unaccent(document) COLLATE italian);
    word text;
BEGIN
    FOREACH word IN ARRAY coalesce(regexp_split_to_array(words, '[\s\u00A0]+'), '{}') LOOP
        IF strpos(plain, lower(unaccent(word) COLLATE italian)) = 0 THEN
            RETURN false;
        END IF;
    END LOOP;
    RETURN true;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS contains_all_words(text, text);
DROP EXTENSION IF EXISTS unaccent;
