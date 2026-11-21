create table sessions (
    user_id int8 not null references users (id) on delete cascade,
    created_at timestamptz not null default now(),
    token_hash bytea primary key check (length(token_hash) = 32),
    last_seen_at timestamptz not null default now(),
    expires_at timestamptz not null,
    --
    check (expires_at > created_at)
);

create index on sessions (user_id);
