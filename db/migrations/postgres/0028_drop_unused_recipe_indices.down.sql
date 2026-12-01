BEGIN;

CREATE INDEX IF NOT EXISTS recipe_ingredients_idx ON recipe(ingredients);
CREATE INDEX IF NOT EXISTS recipe_directions_idx ON recipe(directions);

COMMIT;
