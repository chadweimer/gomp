package migrations

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
)

var (
	imageTokenPattern    = regexp.MustCompile(`\{\{image:[^}]+\}\}`)
	blockHTMLTagPattern  = regexp.MustCompile(`(?i)<\/?(p|div|ul|ol|li|blockquote|hr|h[1-6]|table)\b`)
	lineBreakReplacer    = strings.NewReplacer("\r\n", "<br>", "\r", "<br>", "\n", "<br>")
	htmlConverter        = newHTMLToMarkdownConverter()
	markdownHTMLRenderer = goldmark.New(
		goldmark.WithExtensions(extension.Strikethrough),
		goldmark.WithRendererOptions(goldmarkhtml.WithUnsafe()),
	)
)

type (
	recipeContentRow struct {
		ID                  int64          `db:"id"`
		Ingredients         sql.NullString `db:"ingredients"`
		Directions          sql.NullString `db:"directions"`
		StorageInstructions sql.NullString `db:"storage_instructions"`
		NutritionInfo       sql.NullString `db:"nutrition_info"`
	}

	noteContentRow struct {
		ID   int64          `db:"id"`
		Note sql.NullString `db:"note"`
	}
)

func markdownContentHooks() MigrationHooks {
	return MigrationHooks{
		DirectionUp: DirectionHooks{
			After: markdownContentUp,
		},
		DirectionDown: DirectionHooks{
			After: markdownContentDown,
		},
	}
}

func markdownContentUp(ctx context.Context, mc MigrationContext) error {
	return migrateContentFormat(ctx, mc, htmlToMarkdown)
}

func markdownContentDown(ctx context.Context, mc MigrationContext) error {
	return migrateContentFormat(ctx, mc, markdownToHTML)
}

func migrateContentFormat(ctx context.Context, mc MigrationContext, convert func(string) (string, error)) error {
	if err := disableTrigger(ctx, mc, "recipe", "on_recipe_update"); err != nil {
		return err
	}
	if err := disableTrigger(ctx, mc, "recipe_note", "on_recipe_note_update"); err != nil {
		return err
	}

	if err := migrateRecipeContent(ctx, mc, convert); err != nil {
		return err
	}

	if err := migrateNoteContent(ctx, mc, convert); err != nil {
		return err
	}

	if err := enableTrigger(ctx, mc, "recipe", "on_recipe_update"); err != nil {
		return err
	}
	return enableTrigger(ctx, mc, "recipe_note", "on_recipe_note_update")
}

func migrateRecipeContent(ctx context.Context, mc MigrationContext, convert func(string) (string, error)) error {
	var recipes []recipeContentRow
	if err := mc.Tx.SelectContext(ctx, &recipes, "SELECT id, ingredients, directions, storage_instructions, nutrition_info FROM recipe ORDER BY id"); err != nil {
		return fmt.Errorf("selecting recipes for content migration: %w", err)
	}

	updateStmt := mc.Tx.Rebind("UPDATE recipe SET ingredients = ?, directions = ?, storage_instructions = ?, nutrition_info = ? WHERE id = ?")

	for _, r := range recipes {
		ingredients, ingChanged, err := convertNullString(r.Ingredients, convert)
		if err != nil {
			return fmt.Errorf("converting recipe %d ingredients: %w", r.ID, err)
		}
		directions, dirChanged, err := convertNullString(r.Directions, convert)
		if err != nil {
			return fmt.Errorf("converting recipe %d directions: %w", r.ID, err)
		}
		storage, storChanged, err := convertNullString(r.StorageInstructions, convert)
		if err != nil {
			return fmt.Errorf("converting recipe %d storage_instructions: %w", r.ID, err)
		}
		nutrition, nutChanged, err := convertNullString(r.NutritionInfo, convert)
		if err != nil {
			return fmt.Errorf("converting recipe %d nutrition_info: %w", r.ID, err)
		}

		if !ingChanged && !dirChanged && !storChanged && !nutChanged {
			continue
		}

		if _, err := mc.Tx.ExecContext(ctx, updateStmt, ingredients, directions, storage, nutrition, r.ID); err != nil {
			return fmt.Errorf("updating recipe %d content: %w", r.ID, err)
		}
	}

	return nil
}

func migrateNoteContent(ctx context.Context, mc MigrationContext, convert func(string) (string, error)) error {
	var notes []noteContentRow
	if err := mc.Tx.SelectContext(ctx, &notes, "SELECT id, note FROM recipe_note ORDER BY id"); err != nil {
		return fmt.Errorf("selecting recipe notes for content migration: %w", err)
	}

	updateStmt := mc.Tx.Rebind("UPDATE recipe_note SET note = ? WHERE id = ?")

	for _, n := range notes {
		converted, changed, err := convertNullString(n.Note, convert)
		if err != nil {
			return fmt.Errorf("converting recipe_note %d: %w", n.ID, err)
		}
		if !changed {
			continue
		}

		if _, err := mc.Tx.ExecContext(ctx, updateStmt, converted, n.ID); err != nil {
			return fmt.Errorf("updating recipe_note %d: %w", n.ID, err)
		}
	}

	return nil
}

func convertNullString(val sql.NullString, convert func(string) (string, error)) (sql.NullString, bool, error) {
	if !val.Valid || val.String == "" {
		return val, false, nil
	}

	converted, err := convert(val.String)
	if err != nil {
		return val, false, err
	}

	return sql.NullString{String: converted, Valid: true}, converted != val.String, nil
}

func newHTMLToMarkdownConverter() *converter.Converter {
	conv := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(
				commonmark.WithListEndComment(false),
			),
			strikethrough.NewStrikethroughPlugin(),
		),
	)

	// Render unsupported block/inline tags as plain paragraphs or inline text to match editor/viewer support.
	for _, tag := range []string{"h1", "h2", "h3", "h4", "h5", "h6", "pre"} {
		conv.Register.RendererFor(tag, converter.TagTypeBlock, base.RenderAsPlaintextWrapper, converter.PriorityEarly)
	}
	for _, tag := range []string{"code", "var", "samp", "kbd", "tt"} {
		conv.Register.RendererFor(tag, converter.TagTypeInline, base.RenderAsPlaintextWrapper, converter.PriorityEarly)
	}

	// Preserve <u> as inline HTML while converting its children as Markdown.
	conv.Register.RendererFor("u", converter.TagTypeInline, renderAsHTMLWrapper, converter.PriorityStandard)

	return conv
}

// renderAsHTMLWrapper renders an HTML element wrapper around Markdown-converted children,
// supporting both block tags (separated by blank lines like base.RenderAsHTMLWrapper) and inline tags.
func renderAsHTMLWrapper(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	var buf bytes.Buffer
	ctx.RenderChildNodes(ctx, &buf, n)
	content := buf.String()
	if content == "" {
		return converter.RenderSuccess
	}

	tagName := strings.ToLower(n.Data)
	tagType, _ := ctx.GetTagType(tagName)

	var wrapped string
	if tagType == converter.TagTypeBlock {
		wrapped = fmt.Sprintf("<%s>\n\n%s\n\n</%s>", tagName, content, tagName)
	} else {
		wrapped = fmt.Sprintf("<%s>%s</%s>", tagName, content, tagName)
	}

	if _, err := w.WriteString(wrapped); err != nil {
		return converter.RenderTryNext
	}
	return converter.RenderSuccess
}

func htmlToMarkdown(input string) (string, error) {
	if strings.TrimSpace(input) == "" {
		return "", nil
	}

	protected, tokens := protectImageTokens(input)

	// Legacy pre-WYSIWYG text used raw newlines without block-level HTML tags.
	// Convert those line breaks to <br> so HTML parsing preserves line breaks as Markdown hard breaks.
	if (strings.ContainsRune(protected, '\n') || strings.ContainsRune(protected, '\r')) && !blockHTMLTagPattern.MatchString(protected) {
		protected = lineBreakReplacer.Replace(protected)
	}

	md, err := htmlConverter.ConvertString(protected)
	if err != nil {
		return "", err
	}

	restored := restoreImageTokens(md, tokens)
	return strings.Trim(restored, "\r\n"), nil
}

func markdownToHTML(input string) (string, error) {
	if strings.TrimSpace(input) == "" {
		return "", nil
	}

	protected, tokens := protectImageTokens(input)

	var buf bytes.Buffer
	if err := markdownHTMLRenderer.Convert([]byte(protected), &buf); err != nil {
		return "", err
	}

	restored := restoreImageTokens(buf.String(), tokens)
	return strings.TrimSpace(restored), nil
}

type imageTokenPlaceholder struct {
	sentinel string
	original string
}

func protectImageTokens(input string) (string, []imageTokenPlaceholder) {
	var placeholders []imageTokenPlaceholder
	idx := 0
	replaced := imageTokenPattern.ReplaceAllStringFunc(input, func(match string) string {
		for {
			candidate := fmt.Sprintf("GOMPMDIMAGETOKEN%dX", idx)
			idx++
			if !strings.Contains(input, candidate) {
				placeholders = append(placeholders, imageTokenPlaceholder{
					sentinel: candidate,
					original: match,
				})
				return candidate
			}
		}
	})
	return replaced, placeholders
}

func restoreImageTokens(input string, placeholders []imageTokenPlaceholder) string {
	result := input
	for _, p := range placeholders {
		result = strings.ReplaceAll(result, p.sentinel, p.original)
	}
	return result
}
