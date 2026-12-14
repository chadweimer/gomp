import { describe, it, expect } from 'vitest';
import { markdownToHtml, sanitizeHTML } from './utils';

describe('utils', () => {
  describe('sanitizeHTML', () => {
    it('preserves target and data-image attributes on allowed tags', () => {
      const input = '<a href="https://example.com" target="_blank">Link</a><img src="thumb.jpg" data-image="foo.jpg">';
      const output = sanitizeHTML(input);
      expect(output).toContain('target="_blank"');
      expect(output).toContain('data-image="foo.jpg"');
    });

    it('preserves safe style properties and span tags while stripping dangerous ones', () => {
      const input = '<div style="margin: 10px; position: fixed; background: url(javascript:alert(1));"><span style="height: 100px; display: block;">text</span></div>';
      const output = sanitizeHTML(input);
      expect(output).toContain('<span');
      expect(output).toContain('height: 100px');
      expect(output).not.toContain('display: block');
      expect(output).not.toContain('margin: 10px');
      expect(output).not.toContain('position');
      expect(output).not.toContain('javascript');
    });
  });

  describe('markdownToHtml', () => {
    it('returns empty string for null, undefined, empty, or whitespace-only input', () => {
      expect(markdownToHtml(null, 1)).toBe('');
      expect(markdownToHtml('', 1)).toBe('');
      expect(markdownToHtml(undefined, 1)).toBe('');
      expect(markdownToHtml('   ', 1)).toBe('');
    });

    it('renders formatting including bold, italic, underline, strikethrough, lists, blockquote, hr, and links', () => {
      const md = [
        'Use **fresh** *basil*, <u>warm</u>, ~~old~~.',
        '',
        '- Flour',
        '- [Sugar](https://example.com)',
        '',
        '> Tip here',
        '',
        '---',
      ].join('\n');

      const output = markdownToHtml(md, 42);
      expect(output).toContain('<strong>fresh</strong>');
      expect(output).toContain('<em>basil</em>');
      expect(output).toContain('<u>warm</u>');
      expect(output).toContain('<s>old</s>');
      expect(output).toContain('<ul>');
      expect(output).toContain('<li><p>Flour</p></li>');
      expect(output).toContain('<a target="_blank" rel="noopener noreferrer" href="https://example.com">Sugar</a>');
      expect(output).toContain('<blockquote>');
      expect(output).toContain('<hr>');
    });

    it('replaces image tokens with clickable lazy images by default', () => {
      const directions = 'Step 1: Mix. {{image:my_pancakes_1.jpg}} Step 2: Cook.';
      const output = markdownToHtml(directions, 42);
      expect(output).toBe(
        '<p>Step 1: Mix. <a href="/uploads/recipes/42/images/my_pancakes_1.jpg" target="_blank" rel="noopener noreferrer"><img loading="lazy" src="/uploads/recipes/42/images/my_pancakes_1.jpg" alt="my_pancakes_1.jpg" data-image="my_pancakes_1.jpg"></a> Step 2: Cook.</p>',
      );
    });

    it('replaces image tokens with plain lazy images when clickable is false', () => {
      const directions = 'Step 1: Mix. {{image:pancakes.jpg}} Step 2: Cook.';
      const output = markdownToHtml(directions, 42, false);
      expect(output).toBe(
        '<p>Step 1: Mix. <img loading="lazy" src="/uploads/recipes/42/images/pancakes.jpg" alt="pancakes.jpg" data-image="pancakes.jpg"> Step 2: Cook.</p>',
      );
    });

    it('preserves width and height attributes on image tokens', () => {
      const directions = '{{image:my_cake_2.png|width=300|height=400px}}';
      const output = markdownToHtml(directions, 10, false);
      expect(output).toContain('data-image="my_cake_2.png"');
      expect(output).toContain('data-width="300px"');
      expect(output).toContain('data-height="400px"');
      expect(output).toContain('width: 300px');
      expect(output).toContain('height: 400px');
    });

    it('sanitizes dangerous HTML inside markdown', () => {
      const md = 'Hello <script>alert(1)</script> [bad](javascript:alert(1))';
      const output = markdownToHtml(md, 1);
      expect(output).not.toContain('<script');
      expect(output).not.toContain('javascript:');
    });

    it('renders blank-line paragraphs consistently with Tiptap markdown', () => {
      expect(markdownToHtml('text\n\ntext', 1)).toBe('<p>text</p><p>text</p>');
      expect(markdownToHtml('text\n\n\n\ntext', 1)).toBe('<p>text</p><p></p><p>text</p>');
      expect(markdownToHtml('text\n\n\n\n&nbsp;\n\ntext', 1)).toBe(
        '<p>text</p><p></p><p></p><p>text</p>',
      );
      expect(markdownToHtml('text\n\n&nbsp;\n\ntext', 1)).toBe(
        '<p>text</p><p></p><p>text</p>',
      );
      expect(markdownToHtml('- a\n- b\n\ntext', 1)).toBe(
        '<ul><li><p>a</p></li><li><p>b</p></li></ul><p>text</p>',
      );
      expect(markdownToHtml('- a\n- b\n\n\n\ntext', 1)).toBe(
        '<ul><li><p>a</p></li><li><p>b</p></li></ul><p></p><p>text</p>',
      );
      expect(markdownToHtml('\n\ntext', 1)).toBe('<p></p><p>text</p>');
      expect(markdownToHtml('text\n\n', 1)).toBe('<p>text</p><p></p>');
    });

    it('renders headings as paragraphs instead of throwing', () => {
      expect(markdownToHtml('# **Title** here\n\nBody', 1)).toBe('<p><strong>Title</strong> here</p><p>Body</p>');
      expect(markdownToHtml('Title\n---\n\nBody', 1)).toBe('<p>Title</p><p>Body</p>');
    });

    it('preserves text inside inline codespans, fenced code blocks, and tables', () => {
      expect(markdownToHtml('Use `a < b & c` here', 1)).toBe('<p>Use a &lt; b &amp; c here</p>');
      expect(markdownToHtml('```\nline 1\nline 2\n```', 1)).toBe('<p>line 1<br>line 2</p>');
      expect(markdownToHtml('| **Item** | Qty |\n| --- | --- |\n| Flour | 1 cup |', 1)).toBe(
        '<p><strong>Item</strong> | Qty</p><p>Flour | 1 cup</p>',
      );
    });

    it('keeps bare URLs and emails as plain text while preserving explicit links and strikethrough', () => {
      expect(markdownToHtml('See https://en.wikipedia.org/wiki/Chocolate\\_chip\\_cookie.', 1)).toBe(
        '<p>See https://en.wikipedia.org/wiki/Chocolate_chip_cookie.</p>',
      );
      expect(markdownToHtml('Contact john\\_doe@example.com.', 1)).toBe(
        '<p>Contact john_doe@example.com.</p>',
      );
      expect(markdownToHtml('See [recipe](https://en.wikipedia.org/wiki/Chocolate_chip_cookie).', 1)).toBe(
        '<p>See <a target="_blank" rel="noopener noreferrer" href="https://en.wikipedia.org/wiki/Chocolate_chip_cookie">recipe</a>.</p>',
      );
      expect(markdownToHtml('See <https://en.wikipedia.org/wiki/Chocolate_chip_cookie>.', 1)).toBe(
        '<p>See <a target="_blank" rel="noopener noreferrer" href="https://en.wikipedia.org/wiki/Chocolate_chip_cookie">https://en.wikipedia.org/wiki/Chocolate_chip_cookie</a>.</p>',
      );
      expect(markdownToHtml('Use ~~margarine~~ butter.', 1)).toBe('<p>Use <s>margarine</s> butter.</p>');
    });
  });
});
