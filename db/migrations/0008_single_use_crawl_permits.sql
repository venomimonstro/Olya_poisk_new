BEGIN;
ALTER TABLE crawl.jobs ADD COLUMN robots_permitted boolean NOT NULL DEFAULT false,
 ADD COLUMN page_permitted boolean NOT NULL DEFAULT false,
 ADD CHECK(NOT page_permitted OR robots_permitted);
COMMIT;
