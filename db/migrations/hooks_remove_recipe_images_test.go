package migrations

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chadweimer/gomp/fileaccess"
	fileaccessmock "github.com/chadweimer/gomp/mocks/fileaccess"
	"go.uber.org/mock/gomock"
)

func Test_removeRecipeImages_Down_SQLiteIntegration(t *testing.T) {
	db := openTestSQLite(t)
	filesRoot := t.TempDir()
	fsDriver, err := fileaccess.CreateDriver(fileaccess.FilesConfig{Path: filesRoot})
	if err != nil {
		t.Fatalf("CreateDriver() error: %v", err)
	}

	runner, err := NewRunner(db, "sqlite")
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}

	ctx := t.Context()
	deps := Deps{Files: fsDriver}

	// Migrate up through 0009_remove_recipe_images
	if err := runner.Steps(ctx, 9, deps); err != nil {
		t.Fatalf("Steps(9) error: %v", err)
	}

	// Seed recipes:
	// - recipe 1: has 2 images on disk, main_image_name = "photo2.jpg"
	// - recipe 2: has 1 image on disk, main_image_name = ""
	// - recipe 3: has no images on disk, main_image_name = "missing.jpg"
	seedSQL := `
		INSERT INTO recipe (id, name, ingredients, directions, main_image_name) VALUES
			(1, 'Pasta', 'pasta', 'boil', 'photo2.jpg'),
			(2, 'Soup', 'broth', 'simmer', ''),
			(3, 'Salad', 'lettuce', 'toss', 'missing.jpg');
	`
	if _, err := db.ExecContext(ctx, seedSQL); err != nil {
		t.Fatalf("seeding recipes: %v", err)
	}

	saveUpload := func(relPath string) {
		t.Helper()
		if err := fsDriver.Save(relPath, bytes.NewReader([]byte("img"))); err != nil {
			t.Fatalf("saving %s: %v", relPath, err)
		}
	}
	saveUpload(filepath.Join("uploads", "recipes", "1", "images", "photo1.jpg"))
	saveUpload(filepath.Join("uploads", "recipes", "1", "images", "photo2.jpg"))
	saveUpload(filepath.Join("uploads", "recipes", "2", "images", "only.jpg"))
	// Orphaned upload directory for a nonexistent recipe ID should be ignored
	saveUpload(filepath.Join("uploads", "recipes", "999", "images", "orphan.jpg"))
	// Subdirectory inside images/ should be ignored
	if err := os.MkdirAll(filepath.Join(filesRoot, "uploads", "recipes", "1", "images", "nested"), 0750); err != nil {
		t.Fatalf("creating nested dir: %v", err)
	}

	// Step down -1 (rolls back 0009_remove_recipe_images)
	if err := runner.Steps(ctx, -1, deps); err != nil {
		t.Fatalf("Steps(-1) error: %v", err)
	}
	assertCurrentVersion(t, db, 8)

	type imageRow struct {
		ID           int64  `db:"id"`
		RecipeID     int64  `db:"recipe_id"`
		Name         string `db:"name"`
		URL          string `db:"url"`
		ThumbnailURL string `db:"thumbnail_url"`
	}
	var gotImages []imageRow
	if err := db.SelectContext(ctx, &gotImages, "SELECT id, recipe_id, name, url, thumbnail_url FROM recipe_image ORDER BY recipe_id, name"); err != nil {
		t.Fatalf("selecting recipe_image: %v", err)
	}

	if len(gotImages) != 3 {
		t.Fatalf("got %d recipe_image rows, want 3: %+v", len(gotImages), gotImages)
	}

	wantImages := []imageRow{
		{
			RecipeID:     1,
			Name:         "photo1.jpg",
			URL:          "/uploads/recipes/1/images/photo1.jpg",
			ThumbnailURL: "/uploads/recipes/1/thumbs/photo1.jpg",
		},
		{
			RecipeID:     1,
			Name:         "photo2.jpg",
			URL:          "/uploads/recipes/1/images/photo2.jpg",
			ThumbnailURL: "/uploads/recipes/1/thumbs/photo2.jpg",
		},
		{
			RecipeID:     2,
			Name:         "only.jpg",
			URL:          "/uploads/recipes/2/images/only.jpg",
			ThumbnailURL: "/uploads/recipes/2/thumbs/only.jpg",
		},
	}

	var photo2ID int64
	for i, want := range wantImages {
		got := gotImages[i]
		if got.RecipeID != want.RecipeID || got.Name != want.Name || got.URL != want.URL || got.ThumbnailURL != want.ThumbnailURL {
			t.Errorf("image[%d] = %+v, want %+v", i, got, want)
		}
		if got.RecipeID == 1 && got.Name == "photo2.jpg" {
			photo2ID = got.ID
		}
	}

	// Verify recipe.image_id restoration
	type recipeImgID struct {
		ID      int64         `db:"id"`
		ImageID sql.NullInt64 `db:"image_id"`
	}
	var gotRecipes []recipeImgID
	if err := db.SelectContext(ctx, &gotRecipes, "SELECT id, image_id FROM recipe ORDER BY id"); err != nil {
		t.Fatalf("selecting recipes: %v", err)
	}
	if len(gotRecipes) != 3 {
		t.Fatalf("got %d recipes, want 3", len(gotRecipes))
	}
	if !gotRecipes[0].ImageID.Valid || gotRecipes[0].ImageID.Int64 != photo2ID {
		t.Errorf("recipe 1 image_id = %+v, want %d", gotRecipes[0].ImageID, photo2ID)
	}
	if gotRecipes[1].ImageID.Valid {
		t.Errorf("recipe 2 image_id = %+v, want NULL", gotRecipes[1].ImageID)
	}
	if gotRecipes[2].ImageID.Valid {
		t.Errorf("recipe 3 image_id = %+v, want NULL", gotRecipes[2].ImageID)
	}

	// Migrate back UP to v9 and verify main_image_name round-trips cleanly
	if err := runner.Steps(ctx, 1, deps); err != nil {
		t.Fatalf("Steps(1) error: %v", err)
	}
	var mainName string
	if err := db.GetContext(ctx, &mainName, "SELECT main_image_name FROM recipe WHERE id = 1"); err != nil {
		t.Fatalf("reading main_image_name: %v", err)
	}
	if mainName != "photo2.jpg" {
		t.Errorf("recipe 1 main_image_name after round-trip = %q, want %q", mainName, "photo2.jpg")
	}
}

func Test_removeRecipeImages_Down_NilFiles(t *testing.T) {
	db := openTestSQLite(t)
	runner, err := NewRunner(db, "sqlite")
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}

	ctx := t.Context()
	if err := runner.Steps(ctx, 9, Deps{}); err != nil {
		t.Fatalf("Steps(9) error: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO recipe (id, name, ingredients, directions, main_image_name) VALUES (1, 'Pasta', 'pasta', 'boil', 'a.jpg')"); err != nil {
		t.Fatalf("seeding recipe: %v", err)
	}

	if err := runner.Steps(ctx, -1, Deps{}); err != nil {
		t.Fatalf("Steps(-1) with nil Files error: %v", err)
	}
	assertCurrentVersion(t, db, 8)

	var count int
	if err := db.GetContext(ctx, &count, "SELECT COUNT(*) FROM recipe_image"); err != nil {
		t.Fatalf("counting recipe_image: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 recipe_image rows when Files is nil, got %d", count)
	}
}

func Test_removeRecipeImages_Down_FileListErrorRollsBack(t *testing.T) {
	db := openTestSQLite(t)
	runner, err := NewRunner(db, "sqlite")
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}

	ctx := t.Context()
	if err := runner.Steps(ctx, 9, Deps{}); err != nil {
		t.Fatalf("Steps(9) error: %v", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO recipe (id, name, ingredients, directions, main_image_name) VALUES (1, 'Pasta', 'pasta', 'boil', 'a.jpg')"); err != nil {
		t.Fatalf("seeding recipe: %v", err)
	}

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockFiles := fileaccessmock.NewMockDriver(ctrl)
	listErr := errors.New("disk read failed")
	mockFiles.EXPECT().List(filepath.Join("uploads", "recipes", "1", "images")).Return(nil, listErr)

	err = runner.Steps(ctx, -1, Deps{Files: mockFiles})
	if !errors.Is(err, listErr) {
		t.Fatalf("Steps(-1) error = %v, want %v", err, listErr)
	}

	// Verify rollback: still at v9, main_image_name intact, recipe_image table rolled back
	assertCurrentVersion(t, db, 9)
	var mainName string
	if err := db.GetContext(ctx, &mainName, "SELECT main_image_name FROM recipe WHERE id = 1"); err != nil {
		t.Fatalf("main_image_name should still exist after rollback: %v", err)
	}
	if mainName != "a.jpg" {
		t.Errorf("main_image_name = %q, want %q", mainName, "a.jpg")
	}
}
