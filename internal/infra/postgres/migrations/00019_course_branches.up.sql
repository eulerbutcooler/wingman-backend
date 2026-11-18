-- Courses can belong to more than one specialization branch. A shared
-- subject (for example Basic Electrical used by AVR AL and AVR AE) is stored
-- once and appears in every branch catalogue, so its PDFs, figures, vectors
-- and generated content are never duplicated.
ALTER TABLE courses
    ADD COLUMN IF NOT EXISTS branches TEXT[] NOT NULL DEFAULT '{}';

-- Backfill from the legacy description tag written by the course form.
UPDATE courses SET branches = ARRAY['aeo']
WHERE branches = '{}' AND (description LIKE '[AEO]%' OR description LIKE '[LSO]%');

UPDATE courses SET branches = ARRAY['alo']
WHERE branches = '{}' AND description LIKE '[ALO]%';

UPDATE courses SET branches = ARRAY['avr_al']
WHERE branches = '{}' AND (description LIKE '[AVR-AL]%' OR description LIKE '[AL]%');

UPDATE courses SET branches = ARRAY['avr_ae']
WHERE branches = '{}' AND (description LIKE '[AVR-AE]%' OR description LIKE '[AE]%');

UPDATE courses SET branches = ARRAY['avr_aw']
WHERE branches = '{}' AND (description LIKE '[AVR-AW]%' OR description LIKE '[AW]%');

UPDATE courses SET branches = ARRAY['avr_ar']
WHERE branches = '{}' AND (description LIKE '[AVR-AR]%' OR description LIKE '[AR]%');
