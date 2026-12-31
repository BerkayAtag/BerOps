-- Heartbeat ile gelen kullanıcı ve donanım bilgisi. logged_in_user: NULL = bilinmiyor,
-- boş metin = kimse oturum açmamış. Kullanıcı adı kişisel veridir.
ALTER TABLE machines ADD COLUMN logged_in_user text;
ALTER TABLE machines ADD COLUMN manufacturer text NOT NULL DEFAULT '';
ALTER TABLE machines ADD COLUMN model text NOT NULL DEFAULT '';
ALTER TABLE machines ADD COLUMN serial_number text NOT NULL DEFAULT '';
ALTER TABLE machines ADD COLUMN last_boot_at timestamptz;
