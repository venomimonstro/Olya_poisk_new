BEGIN;
ALTER TABLE crawl.jobs DROP CONSTRAINT jobs_quality_reason_check;
ALTER TABLE crawl.jobs ADD CONSTRAINT jobs_quality_reason_check CHECK(quality_reason IN ('','parked_domain','soft_404','placeholder','restricted_offer','adult_media'));
-- Local family-safe exclusion based on the operator-provided audit.
-- Not a claim of official registry status.
SELECT crawl.block_source_host('pornk7.ru','Локальная политика безопасного поиска: в аудите 11.12.2026 выявлена главная страница с явным предложением контента для взрослых.');
COMMIT;
