-- Aşama 12: canlı uzak terminal ve oturum kayıtları.
ALTER TABLE machine_remote ADD COLUMN terminal boolean NOT NULL DEFAULT false;
ALTER TABLE remote_settings ADD COLUMN terminal_all boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN remote_settings.terminal_all IS 'Açıksa terminal, makine bazında ayrıca seçilmeden tüm makinelerde kullanılabilir';

CREATE TABLE terminal_sessions (
    id          uuid        PRIMARY KEY,
    machine_id  uuid        NOT NULL REFERENCES machines (id) ON DELETE CASCADE,
    hostname    text        NOT NULL DEFAULT '',
    user_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    username    text        NOT NULL DEFAULT '',
    shell       text        NOT NULL,
    started_at  timestamptz NOT NULL,
    ended_at    timestamptz,
    exit_code   integer,
    error       text        NOT NULL DEFAULT '',
    transcript  bytea       NOT NULL DEFAULT '',
    truncated   boolean     NOT NULL DEFAULT false
);
CREATE INDEX terminal_sessions_machine_idx ON terminal_sessions (machine_id, started_at DESC);
CREATE INDEX terminal_sessions_started_idx ON terminal_sessions (started_at DESC);
COMMENT ON TABLE terminal_sessions IS 'Canlı terminal oturumları; transcript uçbirim çıktısıdır (yankılanmayan parolalar yer almaz)';
