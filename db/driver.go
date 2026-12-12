package db

//go:generate go tool mockgen -destination=../mocks/db/mocks.gen.go -package=db . Driver,AppConfigurationDriver,BackupDriver,LinkDriver,NoteDriver,RecipeDriver,UserDriver,UserSearchFilterDriver,UserSettingsDriver,TagDriver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"

	"github.com/chadweimer/gomp/db/migrations"
	"github.com/chadweimer/gomp/models"
	"github.com/jmoiron/sqlx"
)

// ---- Begin Standard Errors ----

// ErrNotFound represents the error when a database record cannot be
// found matching the criteria specified by the caller
var ErrNotFound = errors.New("no record found matching supplied criteria")

// ErrAuthenticationFailed represents the error when authenticating fails
var ErrAuthenticationFailed = errors.New("username or password invalid")

// ErrMissingID represents the error when no id is provided on an operation that requires it
var ErrMissingID = errors.New("id is required")

// ErrNoChange represents the error when no database migrations need to be applied
var ErrNoChange = migrations.ErrNoChange

// ErrDirty represents the error when the database is in a dirty migration state
var ErrDirty = migrations.ErrDirty

// ---- End Standard Errors ----

// Driver represents the interface of a backing data store
type Driver interface {
	io.Closer

	MigrateUp(ctx context.Context, deps migrations.Deps) error
	MigrateDown(ctx context.Context, deps migrations.Deps) error
	MigrateSteps(ctx context.Context, steps int, deps migrations.Deps) error

	AppConfiguration() AppConfigurationDriver
	Backups() BackupDriver
	Links() LinkDriver
	Notes() NoteDriver
	Recipes() RecipeDriver
	Users() UserDriver
	UserSearchFilters() UserSearchFilterDriver
	UserSettings() UserSettingsDriver
	Tags() TagDriver
}

// CreateDriver returns a Driver implementation based upon the value of the driver parameter
func CreateDriver(cfg Config) (Driver, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	driver := cfg.Driver
	if driver == "" {
		slog.Debug("Database driver is empty. Will attempt to infer...")
		var err error
		driver, err = getDbDriverFromURL(cfg.URL)
		if err != nil {
			return nil, err
		}
	}
	slog.Debug("Using database driver", "value", driver)

	switch driver {
	case PostgresDriverName:
		return openPostgres(cfg.URL)
	case SQLiteDriverName:
		return openSQLite(cfg.URL)
	default:
		return nil, fmt.Errorf("invalid DatabaseDriver '%s' specified", driver)
	}
}

func getDbDriverFromURL(connectionURL url.URL) (string, error) {
	switch connectionURL.Scheme {
	case "file":
		return SQLiteDriverName, nil
	case "postgres":
		return PostgresDriverName, nil
	default:
		return "", errors.New("unable to infer a value for database driver")
	}
}

func runMigrations(db *sqlx.DB, driverName string, op func(*migrations.Runner) error) error {
	runner, err := migrations.NewRunner(db, driverName)
	if err != nil {
		return err
	}

	return op(runner)
}

// AppConfigurationDriver provides functionality to edit and retrieve application configuration.
type AppConfigurationDriver interface {
	// Read retrieves the application configuration from the database.
	Read(ctx context.Context) (*models.AppConfiguration, error)

	// Update stores the application configuration in the database
	// using a dedicated transaction that is committed if there are not errors.
	Update(ctx context.Context, cfg *models.AppConfiguration) error
}

// BackupDriver provides functionality to backup and restore all data and files.
type BackupDriver interface {
	// Export retrieves all data from the database
	Export(ctx context.Context) (*models.BackupData, error)

	// Import restores all data from the backup, deleting any existing data first
	Import(ctx context.Context, backup *models.BackupData) error
}

// LinkDriver provides functionality to edit and retrieve recipe links.
type LinkDriver interface {
	// Create stores a link between 2 recipes in the database as a new record
	// using a dedicated transaction that is committed if there are not errors.
	Create(ctx context.Context, recipeID, destRecipeID int64) error

	// Delete removes the linked recipe from the database using a dedicated transaction
	// that is committed if there are not errors.
	Delete(ctx context.Context, recipeID, destRecipeID int64) error

	// List retrieves all recipes linked to recipe with the specified id.
	List(ctx context.Context, recipeID int64) (*[]models.RecipeCompact, error)
}

// NoteDriver provides functionality to edit and retrieve notes attached to recipes.
type NoteDriver interface {
	// Create stores the note in the database as a new record using
	// a dedicated transaction that is committed if there are not errors.
	Create(ctx context.Context, note *models.Note) error

	// Update stores the note in the database by updating the existing record with the specified
	// id using a dedicated transaction that is committed if there are not errors.
	Update(ctx context.Context, note *models.Note) error

	// Delete removes the specified note from the database using a dedicated transaction
	// that is committed if there are not errors.
	Delete(ctx context.Context, recipeID, noteID int64) error

	// List retrieves all notes associated with the recipe with the specified id.
	List(ctx context.Context, recipeID int64) (*[]models.Note, error)
}

// RecipeDriver provides functionality to edit and retrieve recipes.
type RecipeDriver interface {
	// Create stores the recipe in the database as a new record using
	// a dedicated transaction that is committed if there are not errors.
	Create(ctx context.Context, recipe *models.Recipe) error

	// Read retrieves the information about the recipe from the database, if found.
	// If no recipe exists with the specified ID, a ErrNotFound error is returned.
	Read(ctx context.Context, id int64) (*models.Recipe, error)

	// Update stores the specified recipe in the database by updating the
	// existing record with the specified id using a dedicated transaction
	// that is committed if there are not errors.
	//
	// This operation ignores the following fields on the recipe, since they are not expected to be updated by this method:
	// - CreatedAt: this field is set when the recipe is created and should not be updated after that
	// - ModifiedAt: this field is set when the recipe is updated and should not be updated directly by this method
	// - State: this field is expected to be updated using the Patch method, not this method
	// - MainImageName: this field is expected to be updated using the Patch method, not this method
	// - Rating: this field is expected to be updated using the Patch method, not this method
	Update(ctx context.Context, recipe *models.Recipe) error

	// Patch updates the specified fields on the recipe in the database by updating the
	// existing record with the specified id using a dedicated transaction that is committed if there are not errors.
	//
	// Only the fields specified in the patch will be updated.
	// Any field with a nil value in the patch will not be updated on the recipe.
	Patch(ctx context.Context, id int64, patch *models.RecipePatch) error

	// Delete removes the specified recipe from the database using a dedicated transaction
	// that is committed if there are not errors. Note that this method does not delete
	// any attachments that we associated with the deleted recipe.
	Delete(ctx context.Context, id int64) error

	// BulkPatch updates the specified fields on multiple recipes in the database
	// using a dedicated transaction that is committed if there are no errors.
	// Only existing recipes will be modified; non-existent IDs are ignored.
	BulkPatch(ctx context.Context, patch *models.RecipeBulkPatch) error

	// BulkDelete removes the specified recipes from the database using a dedicated transaction
	// that is committed if there are no errors.
	// Only existing recipes will be deleted; non-existent IDs are ignored.
	BulkDelete(ctx context.Context, ids []int64) error

	// Find retrieves all recipes matching the specified search filter and within the range specified.
	Find(ctx context.Context, filter *models.SearchFilter, page int64, count int64) (*[]models.RecipeCompact, int64, error)
}

// UserDriver provides functionality to edit and authenticate users.
type UserDriver interface {
	// Authenticate verifies the username and password combination match an existing user
	Authenticate(ctx context.Context, username, password string) (*models.User, error)

	// Create stores the user in the database as a new record using
	// a dedicated transaction that is committed if there are not errors.
	Create(ctx context.Context, user *models.User, password string) error

	// Read retrieves the information about the user from the database, if found.
	// If no user exists with the specified ID, a ErrNotFound error is returned.
	Read(ctx context.Context, id int64) (*UserWithPasswordHash, error)

	// Update stores the user in the database by updating the existing record with the specified
	// id using a dedicated transaction that is committed if there are not errors.
	Update(ctx context.Context, user *models.User) error

	// Delete removes the specified user from the database using a dedicated transaction
	// that is committed if there are not errors.
	Delete(ctx context.Context, id int64) error

	// List retrieves users in the database according to pagination parameters.
	// Returns a slice of User items, the total count of users, and any error encountered.
	List(ctx context.Context, page, count int64) (*[]models.User, int64, error)

	// UpdatePassword updates the associated user's password, first verifying that the existing
	// password is correct, using a dedicated transaction that is committed if there are not errors.
	UpdatePassword(ctx context.Context, id int64, password, newPassword string) error
}

// UserSearchFilterDriver provides functionality to edit and retrieve user saved search filters.
type UserSearchFilterDriver interface {
	// Create stores the search filter in the database as a new record using
	// a dedicated transaction that is committed if there are not errors.
	Create(ctx context.Context, filter *models.SavedSearchFilter) error

	// Read retrieves the information about the search filter from the database, if found.
	// If no filter exists with the specified ID, a ErrNotFound error is returned.
	Read(ctx context.Context, userID int64, filterID int64) (*models.SavedSearchFilter, error)

	// Update stores the filter in the database by updating the existing record with the specified
	// id using a dedicated transaction that is committed if there are not errors.
	Update(ctx context.Context, filter *models.SavedSearchFilter) error

	// Delete removes the specified filter from the database using a dedicated transaction
	// that is committed if there are not errors.
	Delete(ctx context.Context, userID int64, filterID int64) error

	// List retrieves a user's saved search filters according to pagination parameters.
	// Returns a slice of SavedSearchFilterCompact items, the total count of search filters, and any error encountered.
	List(ctx context.Context, userID, page, count int64) (*[]models.SavedSearchFilterCompact, int64, error)
}

// UserSettingsDriver provides functionality to edit and retrieve user settings.
type UserSettingsDriver interface {
	// Read retrieves the settings for the specified user from the database, if found.
	// If no user exists with the specified ID, a ErrNotFound error is returned.
	Read(ctx context.Context, id int64) (*models.UserSettings, error)

	// Update stores the specified user settings in the database by updating the
	// existing record using a dedicated transaction that is committed if there are not errors.
	Update(ctx context.Context, settings *models.UserSettings) error
}

// TagDriver provides functionality to retrieve tags across recipes.
type TagDriver interface {
	// List retrieves tags across all recipes in the database according to sort and pagination parameters.
	// Returns a slice of Tag items, the total count of unique tags, and any error encountered.
	List(ctx context.Context, sortBy models.TagSortBy, sortDir models.SortDir, page int64, count int64) (*[]models.Tag, int64, error)
}
