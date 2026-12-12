package migrations

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/chadweimer/gomp/fileaccess"
)

const removeRecipeImagesDataKey = "remove_recipe_images.recipes"

type recipeMainImageRow struct {
	ID            int64  `db:"id"`
	MainImageName string `db:"main_image_name"`
}

func removeRecipeImagesHooks() MigrationHooks {
	return MigrationHooks{
		DirectionDown: DirectionHooks{
			Before: removeRecipeImagesBeforeDown,
			After:  removeRecipeImagesAfterDown,
		},
	}
}

func removeRecipeImagesBeforeDown(ctx context.Context, mc MigrationContext) error {
	var recipes []recipeMainImageRow
	if err := mc.Tx.SelectContext(ctx, &recipes, "SELECT id, main_image_name FROM recipe ORDER BY id"); err != nil {
		return fmt.Errorf("reading recipes before restoring recipe_image table: %w", err)
	}

	mc.Data[removeRecipeImagesDataKey] = recipes
	return nil
}

func removeRecipeImagesAfterDown(ctx context.Context, mc MigrationContext) error {
	if mc.Files == nil {
		slog.WarnContext(ctx, "Skipping recipe_image restoration during migration down because no fileaccess driver was provided")
		return nil
	}

	recipes, ok := mc.Data[removeRecipeImagesDataKey].([]recipeMainImageRow)
	if !ok {
		return errors.New("missing recipe main image state from before-down hook")
	}

	for _, recipe := range recipes {
		if err := insertRecipeImages(ctx, recipe, mc); err != nil {
			return err
		}
	}

	return nil
}

func insertRecipeImages(ctx context.Context, recipe recipeMainImageRow, mc MigrationContext) error {
	insertStmt := mc.Tx.Rebind("INSERT INTO recipe_image (recipe_id, name, url, thumbnail_url) VALUES (?, ?, ?, ?) RETURNING id")
	updateMainStmt := mc.Tx.Rebind("UPDATE recipe SET image_id = ? WHERE id = ?")

	imagesDir := filepath.Join(fileaccess.UploadDirectoryName, "recipes", strconv.FormatInt(recipe.ID, 10), "images")
	entries, err := mc.Files.List(imagesDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("listing uploaded images for recipe %d: %w", recipe.ID, err)
	}

	imageNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			imageNames = append(imageNames, entry.Name())
		}
	}
	slices.Sort(imageNames)

	for _, imageName := range imageNames {
		imgURL := fmt.Sprintf("/%s/recipes/%d/images/%s", fileaccess.UploadDirectoryName, recipe.ID, imageName)
		thumbURL := fmt.Sprintf("/%s/recipes/%d/thumbs/%s", fileaccess.UploadDirectoryName, recipe.ID, imageName)

		var imageID int64
		if err := mc.Tx.GetContext(ctx, &imageID, insertStmt, recipe.ID, imageName, imgURL, thumbURL); err != nil {
			return fmt.Errorf("inserting recipe_image %q for recipe %d: %w", imageName, recipe.ID, err)
		}

		if recipe.MainImageName != "" && imageName == recipe.MainImageName {
			if _, err := mc.Tx.ExecContext(ctx, updateMainStmt, imageID, recipe.ID); err != nil {
				return fmt.Errorf("restoring main image_id %d for recipe %d: %w", imageID, recipe.ID, err)
			}
		}
	}
	return nil
}
