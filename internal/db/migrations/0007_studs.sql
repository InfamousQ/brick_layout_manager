-- Studs can be turned off (8 Dec 2026, rules 82–83): per plate, as "studs" inside
-- each plate's JSON (missing means on, so existing plates keep their studs),
-- and for the module's base, the black area no plate covers.
ALTER TABLE modules ADD COLUMN base_studs boolean NOT NULL DEFAULT true;
