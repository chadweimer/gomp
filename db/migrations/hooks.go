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

	// markdown_content
	markdownHooks := markdownContentHooks()
	registerHooks("postgres", 29, markdownHooks)
	registerHooks("sqlite", 12, markdownHooks)
}
