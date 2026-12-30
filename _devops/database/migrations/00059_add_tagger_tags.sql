-- +goose Up

-- Scryfall Tagger's oracle tags, replaced as a whole every day. Unrelated to
-- the tags users put on a deck's cards.
CREATE TABLE tamiyo.tagger_tags (
    id uuid PRIMARY KEY,
    slug text NOT NULL,
    label text NOT NULL,
    -- cards of the tag and of its descendants
    card_count integer NOT NULL
);

-- No foreign keys: the file is stored as published.
CREATE TABLE tamiyo.tagger_tag_parents (
    tag_id uuid NOT NULL,
    parent_id uuid NOT NULL,
    PRIMARY KEY (tag_id, parent_id)
);

-- Direct taggings only.
CREATE TABLE tamiyo.tagger_taggings (
    oracle_id uuid NOT NULL,
    tag_id uuid NOT NULL,
    PRIMARY KEY (oracle_id, tag_id)
);

-- +goose Down
DROP TABLE tamiyo.tagger_taggings;
DROP TABLE tamiyo.tagger_tag_parents;
DROP TABLE tamiyo.tagger_tags;
