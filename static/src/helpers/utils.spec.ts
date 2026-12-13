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
    it('returns empty string for null, undefined, or empty input', () => {
      expect(markdownToHtml(globalThis.document.body, null, 1)).toBe('');
      expect(markdownToHtml(globalThis.document.body, '', 1)).toBe('');
      expect(markdownToHtml(globalThis.document.body, undefined, 1)).toBe('');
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

      const output = markdownToHtml(globalThis.document.body, md, 42);
      expect(output).toContain('<strong>fresh</strong>');
      expect(output).toContain('<em>basil</em>');
      expect(output).toContain('<u>warm</u>');
      expect(output).toContain('<del>old</del>');
      expect(output).toContain('<ul>');
      expect(output).toContain('<li>Flour</li>');
      expect(output).toContain('<a target="_blank" rel="noopener noreferrer" href="https://example.com">Sugar</a>');
      expect(output).toContain('<blockquote>');
      expect(output).toContain('<hr>');
    });

    it('replaces image tokens with clickable images by default', () => {
      const directions = 'Step 1: Mix. {{image:my_pancakes_1.jpg}} Step 2: Cook.';
      const output = markdownToHtml(globalThis.document.body, directions, 42);
      expect(output).toBe(
        '<p>Step 1: Mix. <a href="/uploads/recipes/42/images/my_pancakes_1.jpg" target="_blank" rel="noopener noreferrer"><img src="/uploads/recipes/42/images/my_pancakes_1.jpg" alt="my_pancakes_1.jpg" data-image="my_pancakes_1.jpg"></a> Step 2: Cook.</p>\n',
      );
    });

    it('replaces image tokens with plain images when clickable is false', () => {
      const directions = 'Step 1: Mix. {{image:pancakes.jpg}} Step 2: Cook.';
      const output = markdownToHtml(globalThis.document.body, directions, 42, false);
      expect(output).toBe(
        '<p>Step 1: Mix. <img src="/uploads/recipes/42/images/pancakes.jpg" alt="pancakes.jpg" data-image="pancakes.jpg"> Step 2: Cook.</p>\n',
      );
    });

    it('preserves width and height attributes on image tokens', () => {
      const directions = '{{image:my_cake_2.png|width=300|height=400px}}';
      const output = markdownToHtml(globalThis.document.body, directions, 10, false);
      expect(output).toContain('data-image="my_cake_2.png"');
      expect(output).toContain('data-width="300px"');
      expect(output).toContain('data-height="400px"');
      expect(output).toContain('width: 300px');
      expect(output).toContain('height: 400px');
    });

    it('sanitizes dangerous HTML inside markdown', () => {
      const md = 'Hello <script>alert(1)</script> [bad](javascript:alert(1))';
      const output = markdownToHtml(globalThis.document.body, md, 1);
      expect(output).not.toContain('<script');
      expect(output).not.toContain('javascript:');
    });

    it('renders blank-line paragraphs consistently with Tiptap markdown', () => {
      expect(markdownToHtml(globalThis.document.body, 'text\n\ntext', 1)).toBe('<p>text</p>\n<p>text</p>\n');
      expect(markdownToHtml(globalThis.document.body, 'text\n\n\n\ntext', 1)).toBe('<p>text</p>\n<p></p>\n<p>text</p>\n');
      expect(markdownToHtml(globalThis.document.body, 'text\n\n\n\n&nbsp;\n\ntext', 1)).toBe(
        '<p>text</p>\n<p></p>\n<p>&nbsp;</p>\n<p>text</p>\n',
      );
      expect(markdownToHtml(globalThis.document.body, 'text\n\n&nbsp;\n\ntext', 1)).toBe(
        '<p>text</p>\n<p>&nbsp;</p>\n<p>text</p>\n',
      );
      expect(markdownToHtml(globalThis.document.body, '- a\n- b\n\ntext', 1)).toBe(
        '<ul>\n<li>a</li>\n<li>b</li>\n</ul>\n<p>text</p>\n',
      );
      expect(markdownToHtml(globalThis.document.body, '- a\n- b\n\n\n\ntext', 1)).toBe(
        '<ul>\n<li>a</li>\n<li>b</li>\n</ul>\n<p></p>\n<p>text</p>\n',
      );
      expect(markdownToHtml(globalThis.document.body, '\n\ntext', 1)).toBe('<p></p>\n<p>text</p>\n');
      expect(markdownToHtml(globalThis.document.body, 'text\n\n', 1)).toBe('<p>text</p>\n<p></p>\n');
    });
  });
});
