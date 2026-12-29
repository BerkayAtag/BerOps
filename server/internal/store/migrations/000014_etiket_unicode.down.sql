DROP INDEX machine_tags_tag_idx;
CREATE INDEX machine_tags_tag_idx ON machine_tags (lower(tag));
ALTER TABLE machine_tags DROP CONSTRAINT machine_tags_tag_check;
ALTER TABLE machine_tags ADD CONSTRAINT machine_tags_tag_check
    CHECK (tag ~ '^[[:alnum:]][[:alnum:] ._-]{0,39}$') NOT VALID;