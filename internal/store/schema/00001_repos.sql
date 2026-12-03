-- +goose Up
CREATE TABLE IF NOT EXISTS repos (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner       TEXT NOT NULL,
    name        TEXT NOT NULL,
    added_at    TEXT NOT NULL,
    setup_bash  TEXT NOT NULL DEFAULT '',
    setup_notes TEXT NOT NULL DEFAULT '',
    squire_status TEXT NOT NULL DEFAULT '',
    squire_error TEXT NOT NULL DEFAULT '',
    squire_request TEXT NOT NULL DEFAULT '',
    UNIQUE(owner, name)
);

-- +goose Down
DROP TABLE repos;
