-- The member's interface language (8 Dec 2026, rule 84): English, Finnish or
-- Swedish. Empty (NULL) for accounts made before languages, until the member
-- next signs in: then the language they are using is saved.
ALTER TABLE users ADD COLUMN language text
	CONSTRAINT users_language_known CHECK (language IN ('en', 'fi', 'sv'));
