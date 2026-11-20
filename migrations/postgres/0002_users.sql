create domain username as text check (value ~ '^[a-z][a-z0-9]{0,63}$');

create domain email as text check (
    length(value) <= 254
        and value = lower(value)
        and value ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'
);

create function set_updated_at() returns trigger
    language plpgsql as
$$
begin
    new.updated_at = now();
    return new;
end
$$;

create table users (
    id int8 generated always as identity primary key,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    username username not null unique,
    email email not null unique,
    password_hash text not null check (password_hash like '$argon2id$%'),
    last_sign_in_at timestamptz
);

create trigger users_set_updated_at
before update on users
for each row execute function set_updated_at();
