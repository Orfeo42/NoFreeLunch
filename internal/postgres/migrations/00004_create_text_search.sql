-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent;

CREATE OR REPLACE FUNCTION contains_all_words(document text, words text) RETURNS boolean
    LANGUAGE sql STABLE PARALLEL SAFE
    RETURN NOT EXISTS (
        SELECT 1
        FROM regexp_split_to_table(words, '[\s\u00A0]+') AS word
        WHERE strpos(lower(unaccent(document) COLLATE italian), lower(unaccent(word) COLLATE italian)) = 0
    );

-- +goose Down
DROP FUNCTION IF EXISTS contains_all_words(text, text);
DROP EXTENSION IF EXISTS unaccent;
