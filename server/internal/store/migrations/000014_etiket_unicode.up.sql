-- Etiket denetimi ve eşleşmesi veritabanının yereline bağlı kalmasın: "C" yerelinde
-- [[:alnum:]] ve lower() Türkçe harfleri tanımaz. İ ve ı, küçültülmeden önce i'ye çevrilir
-- (ICU kök kuralı İ'yi iki karaktere ayırır).
ALTER TABLE machine_tags DROP CONSTRAINT machine_tags_tag_check;
ALTER TABLE machine_tags ADD CONSTRAINT machine_tags_tag_check
    CHECK ((tag COLLATE "und-x-icu") ~ '^[[:alnum:]][[:alnum:] ._-]{0,39}$');
DROP INDEX machine_tags_tag_idx;
CREATE INDEX machine_tags_tag_idx ON machine_tags (lower(translate(tag, 'İı', 'ii') COLLATE "und-x-icu"));