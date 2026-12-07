-- "Rectangle" was renamed "plate" (7 Dec 2026): a module is made out of plates.
-- The column and its type check follow the new name; the data is unchanged.
-- modules_public_not_empty refers to the column and follows the rename by itself.
ALTER TABLE modules RENAME COLUMN rectangles TO plates;
ALTER TABLE modules RENAME CONSTRAINT modules_rectangles_check TO modules_plates_check;
