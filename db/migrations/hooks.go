package migrations

func init() {
	// user_dates
	registerHooks("sqlite", 7, MigrationHooks{
		DirectionUp: DirectionHooks{
			DisableForeignKeys: true,
		},
	})

	// remove_recipe_images
	removeImagesHooks := removeRecipeImagesHooks()
	registerHooks("postgres", 25, removeImagesHooks)
	registerHooks("sqlite", 9, removeImagesHooks)
}
