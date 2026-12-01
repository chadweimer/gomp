BEGIN;

DROP INDEX IF EXISTS recipe_ingredients_idx;
DROP INDEX IF EXISTS recipe_directions_idx;

COMMIT;
