\set ON_ERROR_STOP on
-- Read-only review of stored metadata; no HTTP requests, no URLs or
-- offensive titles printed. Match is a candidate, not legal evidence.
BEGIN READ ONLY;
SET LOCAL statement_timeout='30s';
WITH candidates AS MATERIALIZED (
 SELECT d.id,d.origin_id,CASE WHEN translate(r.title||' '||r.headings,'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') ~ '(порно[ -]+видео|порно[ -]+онлайн|порновидео|porn videos|watch porn)' THEN 'adult_review'
 WHEN translate(r.title||' '||r.headings,'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') ~ '(купить|продажа|заказать)' AND translate(r.title||' '||r.headings,'АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯABCDEFGHIJKLMNOPQRSTUVWXYZ','абвгдеёжзийклмнопрстуфхцчшщъыьэюяabcdefghijklmnopqrstuvwxyz') ~ '(героин|кокаин|мефедрон|гашиш|метамфетамин)' THEN 'offer_review'
 ELSE '' END AS reason
 FROM corpus.documents d JOIN corpus.revisions r ON r.id=d.published_revision_id JOIN crawl.origins o ON o.id=d.origin_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
)
SELECT reason,count(*) AS candidates,count(DISTINCT origin_id) AS origins FROM candidates WHERE reason<>'' GROUP BY reason;
COMMIT;
