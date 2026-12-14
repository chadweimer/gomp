package migrations

import (
	"strings"
	"testing"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
)

func Test_htmlToMarkdown(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "whitespace only",
			input: "   \t\n  ",
			want:  "",
		},
		{
			name:  "paragraphs",
			input: "<p>First step.</p><p>Second step.</p>",
			want:  "First step.\n\nSecond step.",
		},
		{
			name:  "bold and italic",
			input: "<p>Use <strong>fresh</strong> <em>basil</em> and <b>garlic</b> and <i>oil</i>.</p>",
			want:  "Use **fresh** *basil* and **garlic** and *oil*.",
		},
		{
			name:  "underline preserved",
			input: "<p>Serve <u>immediately</u> while hot.</p>",
			want:  "Serve <u>immediately</u> while hot.",
		},
		{
			name:  "underline with nested formatting",
			input: "<p>Serve <u><strong>very</strong> hot</u>.</p>",
			want:  "Serve <u>**very** hot</u>.",
		},
		{
			name:  "empty underline dropped",
			input: "<p>Hello <u></u>world</p>",
			want:  "Hello world",
		},
		{
			name:  "strikethrough",
			input: "<p>Use <s>margarine</s> butter or <del>lard</del>.</p>",
			want:  "Use ~~margarine~~ butter or ~~lard~~.",
		},
		{
			name:  "unordered list",
			input: "<ul><li>Flour</li><li>Sugar</li></ul>",
			want:  "- Flour\n- Sugar",
		},
		{
			name:  "ordered list",
			input: "<ol><li>Preheat</li><li>Bake</li></ol>",
			want:  "1. Preheat\n2. Bake",
		},
		{
			name:  "nested list",
			input: "<ul><li>Dry<ul><li>Flour</li><li>Salt</li></ul></li></ul>",
			want:  "- Dry\n  \n  - Flour\n  - Salt",
		},
		{
			name:  "link",
			input: `<p>See <a href="https://example.com" target="_blank" rel="noopener noreferrer">recipe</a>.</p>`,
			want:  "See [recipe](https://example.com).",
		},
		{
			name:  "hard break",
			input: "<p>Line one<br>Line two</p>",
			want:  "Line one  \nLine two",
		},
		{
			name:  "legacy pre-wysiwyg multiline plain text",
			input: "1 cup flour\n2 eggs\nMix well",
			want:  "1 cup flour  \n2 eggs  \nMix well",
		},
		{
			name:  "image tokens with underscores and dimensions",
			input: "<p>Mix {{image:my_pancakes_1.jpg}} then {{image:my_pancakes_2.png|width=300|height=400px}}</p>",
			want:  "Mix {{image:my_pancakes_1.jpg}} then {{image:my_pancakes_2.png|width=300|height=400px}}",
		},
		{
			name:  "headings flattened to plain paragraphs",
			input: "<h1>Title</h1><h2><strong>Bold</strong> Sub</h2><p>Body</p>",
			want:  "Title\n\n**Bold** Sub\n\nBody",
		},
		{
			name:  "inline code and semantic code tags flattened to plain text",
			input: "<p>Use <code>foo_bar</code> and <kbd>Ctrl+C</kbd>.</p>",
			want:  "Use foo\\_bar and Ctrl+C.",
		},
		{
			name:  "pre and code blocks flattened to plain text",
			input: "<p>Before</p><pre><code>line 1\nline 2</code></pre><p>After</p>",
			want:  "Before\n\nline 1\nline 2\n\nAfter",
		},
		{
			name:  "adjacent lists without list-end comment",
			input: "<ul><li>a</li></ul><ul><li>b</li></ul>",
			want:  "- a\n\n- b",
		},
		{
			name:  "adjacent mixed lists without list-end comment",
			input: "<ul><li>a</li></ul><ol><li>b</li></ol>",
			want:  "- a\n\n1. b",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := htmlToMarkdown(test.input)
			if err != nil {
				t.Fatalf("htmlToMarkdown(%q) error: %v", test.input, err)
			}
			if got != test.want {
				t.Errorf("htmlToMarkdown(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func Test_renderAsHTMLWrapper(t *testing.T) {
	conv := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
		),
	)
	conv.Register.RendererFor("mark", converter.TagTypeInline, renderAsHTMLWrapper, converter.PriorityStandard)
	conv.Register.RendererFor("aside", converter.TagTypeBlock, renderAsHTMLWrapper, converter.PriorityStandard)

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "inline tag wraps children without newlines",
			input: "<p>Use <mark><strong>fresh</strong> herbs</mark>.</p>",
			want:  "Use <mark>**fresh** herbs</mark>.",
		},
		{
			name:  "block tag wraps children with blank lines",
			input: "<aside><p>Tip: <em>chill</em> first.</p></aside>",
			want:  "<aside>\n\nTip: *chill* first.\n\n</aside>",
		},
		{
			name:  "empty wrapper dropped",
			input: "<p>Text<mark></mark></p><aside></aside>",
			want:  "Text",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := conv.ConvertString(test.input)
			if err != nil {
				t.Fatalf("ConvertString(%q) error: %v", test.input, err)
			}
			if got != test.want {
				t.Errorf("ConvertString(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func Test_markdownToHTML(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains []string
	}{
		{
			name:  "empty string",
			input: "",
		},
		{
			name:     "bold italic underline strikethrough",
			input:    "Use **fresh** *basil*, <u>warm</u>, ~~old~~.",
			contains: []string{"<strong>fresh</strong>", "<em>basil</em>", "<u>warm</u>", "<del>old</del>"},
		},
		{
			name:     "lists and links",
			input:    "- Flour\n- [Sugar](https://example.com)",
			contains: []string{"<ul>", "<li>Flour</li>", `<a href="https://example.com">Sugar</a>`},
		},
		{
			name:     "image tokens with underscores and dimensions preserved",
			input:    "Mix {{image:my_pancakes_1.jpg}} and {{image:my_pancakes_2.png|width=300|height=400px}}",
			contains: []string{"{{image:my_pancakes_1.jpg}}", "{{image:my_pancakes_2.png|width=300|height=400px}}"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := markdownToHTML(test.input)
			if err != nil {
				t.Fatalf("markdownToHTML(%q) error: %v", test.input, err)
			}
			if test.input == "" && got != "" {
				t.Fatalf("markdownToHTML(\"\") = %q, want \"\"", got)
			}
			for _, sub := range test.contains {
				if !strings.Contains(got, sub) {
					t.Errorf("markdownToHTML(%q) = %q, expected to contain %q", test.input, got, sub)
				}
			}
		})
	}
}

func Test_markdownContent_UpDown_SQLiteIntegration(t *testing.T) {
	db := openTestSQLite(t)
	runner, err := NewRunner(db, "sqlite")
	if err != nil {
		t.Fatalf("NewRunner() error: %v", err)
	}

	ctx := t.Context()

	// Migrate up to v11 (just before 0012_markdown_content)
	if err := runner.Steps(ctx, 11, Deps{}); err != nil {
		t.Fatalf("Steps(11) error: %v", err)
	}
	assertCurrentVersion(t, db, 11)

	const historicalTS = "2020-01-01T00:00:00Z"

	// Seed recipes covering HTML, legacy multiline plain text, image tokens, and empty fields
	seedRecipesSQL := `
		INSERT INTO recipe (id, name, ingredients, directions, storage_instructions, nutrition_info, created_at, modified_at) VALUES
			(1, 'Pancakes', '<ul><li><strong>1 cup</strong> flour</li><li>1 egg</li></ul>', '<p>Mix <u>well</u> {{image:step_1.jpg|height=300px}}</p>', '<p>Keep <em>cool</em></p>', '<p>250 kcal</p>', ?, ?),
			(2, 'Simple Toast', '2 slices bread' || char(10) || '1 tbsp butter', 'Toast bread' || char(10) || 'Spread butter', '', '', ?, ?);
	`
	if _, err := db.ExecContext(ctx, seedRecipesSQL, historicalTS, historicalTS, historicalTS, historicalTS); err != nil {
		t.Fatalf("seeding recipes: %v", err)
	}

	seedNotesSQL := `
		INSERT INTO recipe_note (id, recipe_id, note, created_at, modified_at) VALUES
			(1, 1, '<p>Added <strong>extra</strong> <u>vanilla</u></p>', ?, ?),
			(2, 2, 'Line one' || char(10) || 'Line two', ?, ?);
	`
	if _, err := db.ExecContext(ctx, seedNotesSQL, historicalTS, historicalTS, historicalTS, historicalTS); err != nil {
		t.Fatalf("seeding recipe notes: %v", err)
	}

	// Migrate up to v12 (0012_markdown_content)
	if err := runner.Steps(ctx, 1, Deps{}); err != nil {
		t.Fatalf("Steps(1) up to v12 error: %v", err)
	}
	assertCurrentVersion(t, db, 12)

	type recipeCheckRow struct {
		ID                  int64  `db:"id"`
		Ingredients         string `db:"ingredients"`
		Directions          string `db:"directions"`
		StorageInstructions string `db:"storage_instructions"`
		NutritionInfo       string `db:"nutrition_info"`
		ModifiedAt          string `db:"modified_at"`
	}
	var gotRecipes []recipeCheckRow
	if err := db.SelectContext(ctx, &gotRecipes, "SELECT id, ingredients, directions, storage_instructions, nutrition_info, modified_at FROM recipe ORDER BY id"); err != nil {
		t.Fatalf("selecting recipes after up: %v", err)
	}
	if len(gotRecipes) != 2 {
		t.Fatalf("got %d recipes, want 2", len(gotRecipes))
	}

	if gotRecipes[0].Ingredients != "- **1 cup** flour\n- 1 egg" {
		t.Errorf("recipe 1 ingredients = %q", gotRecipes[0].Ingredients)
	}
	if gotRecipes[0].Directions != "Mix <u>well</u> {{image:step_1.jpg|height=300px}}" {
		t.Errorf("recipe 1 directions = %q", gotRecipes[0].Directions)
	}
	if gotRecipes[0].StorageInstructions != "Keep *cool*" {
		t.Errorf("recipe 1 storage_instructions = %q", gotRecipes[0].StorageInstructions)
	}
	if gotRecipes[0].NutritionInfo != "250 kcal" {
		t.Errorf("recipe 1 nutrition_info = %q", gotRecipes[0].NutritionInfo)
	}
	if gotRecipes[0].ModifiedAt != historicalTS {
		t.Errorf("recipe 1 modified_at = %q, want preserved %q", gotRecipes[0].ModifiedAt, historicalTS)
	}

	if gotRecipes[1].Ingredients != "2 slices bread  \n1 tbsp butter" {
		t.Errorf("recipe 2 ingredients = %q", gotRecipes[1].Ingredients)
	}
	if gotRecipes[1].Directions != "Toast bread  \nSpread butter" {
		t.Errorf("recipe 2 directions = %q", gotRecipes[1].Directions)
	}
	if gotRecipes[1].ModifiedAt != historicalTS {
		t.Errorf("recipe 2 modified_at = %q, want preserved %q", gotRecipes[1].ModifiedAt, historicalTS)
	}

	type noteCheckRow struct {
		ID         int64  `db:"id"`
		Note       string `db:"note"`
		ModifiedAt string `db:"modified_at"`
	}
	var gotNotes []noteCheckRow
	if err := db.SelectContext(ctx, &gotNotes, "SELECT id, note, modified_at FROM recipe_note ORDER BY id"); err != nil {
		t.Fatalf("selecting notes after up: %v", err)
	}
	if len(gotNotes) != 2 {
		t.Fatalf("got %d notes, want 2", len(gotNotes))
	}
	if gotNotes[0].Note != "Added **extra** <u>vanilla</u>" {
		t.Errorf("note 1 = %q", gotNotes[0].Note)
	}
	if gotNotes[0].ModifiedAt != historicalTS {
		t.Errorf("note 1 modified_at = %q, want preserved %q", gotNotes[0].ModifiedAt, historicalTS)
	}
	if gotNotes[1].Note != "Line one  \nLine two" {
		t.Errorf("note 2 = %q", gotNotes[1].Note)
	}
	if gotNotes[1].ModifiedAt != historicalTS {
		t.Errorf("note 2 modified_at = %q, want preserved %q", gotNotes[1].ModifiedAt, historicalTS)
	}

	// Verify FTS5 still finds converted recipe content
	var ftsID int64
	if err := db.GetContext(ctx, &ftsID, "SELECT rowid FROM recipe_fts WHERE recipe_fts MATCH 'flour'"); err != nil {
		t.Fatalf("querying recipe_fts after up: %v", err)
	}
	if ftsID != 1 {
		t.Errorf("fts match rowid = %d, want 1", ftsID)
	}

	// Verify triggers were recreated and update modified_at on normal updates
	if _, err := db.ExecContext(ctx, "UPDATE recipe SET name = 'Pancakes Updated' WHERE id = 1"); err != nil {
		t.Fatalf("normal recipe update after up: %v", err)
	}
	var updatedRecipeMod string
	if err := db.GetContext(ctx, &updatedRecipeMod, "SELECT modified_at FROM recipe WHERE id = 1"); err != nil {
		t.Fatalf("reading recipe modified_at: %v", err)
	}
	if updatedRecipeMod == historicalTS {
		t.Errorf("expected normal recipe update to bump modified_at, still %q", updatedRecipeMod)
	}

	if _, err := db.ExecContext(ctx, "UPDATE recipe_note SET note = 'Edited note' WHERE id = 2"); err != nil {
		t.Fatalf("normal note update after up: %v", err)
	}
	var updatedNoteMod string
	if err := db.GetContext(ctx, &updatedNoteMod, "SELECT modified_at FROM recipe_note WHERE id = 2"); err != nil {
		t.Fatalf("reading note modified_at: %v", err)
	}
	if updatedNoteMod == historicalTS {
		t.Errorf("expected normal note update to bump modified_at, still %q", updatedNoteMod)
	}

	// Reset modified_at on recipe 1 and note 1 to verify Down migration also preserves modified_at
	if _, err := db.ExecContext(ctx, "UPDATE recipe SET modified_at = ? WHERE id = 1", historicalTS); err != nil {
		t.Fatalf("resetting recipe modified_at: %v", err)
	}
	// Note: the trigger just fired above, so reset via disabling/restoring isn't needed if we check note 1 which wasn't updated,
	// and for recipe 1 let's check recipe 2 which wasn't updated either!
	// Migrate down -1 to v11
	if err := runner.Steps(ctx, -1, Deps{}); err != nil {
		t.Fatalf("Steps(-1) down to v11 error: %v", err)
	}
	assertCurrentVersion(t, db, 11)

	if err := db.SelectContext(ctx, &gotRecipes, "SELECT id, ingredients, directions, storage_instructions, nutrition_info, modified_at FROM recipe ORDER BY id"); err != nil {
		t.Fatalf("selecting recipes after down: %v", err)
	}
	if !strings.Contains(gotRecipes[0].Ingredients, "<strong>1 cup</strong>") || !strings.Contains(gotRecipes[0].Ingredients, "<ul>") {
		t.Errorf("recipe 1 ingredients after down = %q", gotRecipes[0].Ingredients)
	}
	if !strings.Contains(gotRecipes[0].Directions, "<u>well</u>") || !strings.Contains(gotRecipes[0].Directions, "{{image:step_1.jpg|height=300px}}") {
		t.Errorf("recipe 1 directions after down = %q", gotRecipes[0].Directions)
	}
	if gotRecipes[1].ModifiedAt != historicalTS {
		t.Errorf("recipe 2 modified_at after down = %q, want preserved %q", gotRecipes[1].ModifiedAt, historicalTS)
	}

	if err := db.SelectContext(ctx, &gotNotes, "SELECT id, note, modified_at FROM recipe_note ORDER BY id"); err != nil {
		t.Fatalf("selecting notes after down: %v", err)
	}
	if !strings.Contains(gotNotes[0].Note, "<strong>extra</strong>") || !strings.Contains(gotNotes[0].Note, "<u>vanilla</u>") {
		t.Errorf("note 1 after down = %q", gotNotes[0].Note)
	}
	if gotNotes[0].ModifiedAt != historicalTS {
		t.Errorf("note 1 modified_at after down = %q, want preserved %q", gotNotes[0].ModifiedAt, historicalTS)
	}
}
