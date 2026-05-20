-- Remove local/demo catalog data seeded from flodesk-draw.

BEGIN;

DELETE FROM templates
WHERE slug IN (
  'bold-sale-announcement',
  'welcome-to-the-family',
  'spring-newsletter',
  'thank-you-note',
  'find-your-light',
  'quick-update'
);

DELETE FROM categories
WHERE slug IN (
  'share-news',
  'welcome',
  'make-money',
  'say-thanks',
  'inspire',
  'plain-text'
);

COMMIT;

