CREATE TABLE subscriptions (
    chat_id BIGINT,
    repository TEXT,
    last_sha TEXT NOT NULL,
    PRIMARY KEY (chat_id, repository)
);