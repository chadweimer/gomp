import { describe, it, expect } from 'vitest';
import { sanitizeHTML, toPresentationHtml, toStorageHtml } from './utils';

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

  describe('toStorageHtml', () => {
    it('returns empty string for null, undefined, or empty input', () => {
      expect(toStorageHtml(globalThis.document.body, null)).toBe('');
      expect(toStorageHtml(globalThis.document.body, undefined)).toBe('');
      expect(toStorageHtml(globalThis.document.body, '')).toBe('');
    });

    it('returns original html when no images are present', () => {
      const input = '<p>Step 1: Mix ingredients.</p>';
      expect(toStorageHtml(globalThis.document.body, input)).toBe(input);
    });

    it.each([
      {
        scenario: 'replaces image elements with data-image attribute with image sentinels',
        input: 'Step 1: Mix. <img src="/uploads/recipes/42/thumbs/pancakes.jpg" alt="pancakes.jpg" data-image="pancakes.jpg"> Step 2: Cook.',
        expected: 'Step 1: Mix. {{image:pancakes.jpg}} Step 2: Cook.',
      },
      {
        scenario: 'replaces image elements with width and height attribute with extended sentinels',
        input: '<img src="/thumbs/pancakes.jpg" alt="pancakes.jpg" data-image="pancakes.jpg" data-width="300" data-height="400px">',
        expected: '{{image:pancakes.jpg|width=300|height=400px}}',
      },
      {
        scenario: 'replaces multiple image elements with their corresponding sentinels',
        input: '<img src="/thumbs/first.png" data-image="first.png"> then <img src="/thumbs/second.png" data-image="second.png">',
        expected: '{{image:first.png}} then {{image:second.png}}',
      },
      {
        scenario: 'leaves image elements without data-image attribute intact',
        input: '<p>Photo: <img src="https://example.com/external.png" alt="external"></p>',
        expected: '<p>Photo: <img src="https://example.com/external.png" alt="external"></p>',
      },
      {
        scenario: 'handles mixed images with and without data-image attributes',
        input: '<img src="/thumbs/local.png" data-image="local.png"><img src="https://example.com/external.png" alt="external">',
        expected: '{{image:local.png}}<img src="https://example.com/external.png" alt="external">',
      },
    ])('$scenario', ({ input, expected }) => {
      const output = toStorageHtml(globalThis.document.body, input);
      expect(output).toBe(expected);
    });

    it.each([
      {
        scenario: 'round-trips with toPresentationHtml when clickable is false',
        input: 'Step 1: Mix. {{image:pancakes.jpg}} Step 2: Cook.',
      },
      {
        scenario: 'round-trips with toPresentationHtml with height attribute',
        input: 'Step 1: Mix. {{image:pancakes.jpg|height=300px}} Step 2: Cook.',
      },
    ])('$scenario', ({ input }) => {
      const presentation = toPresentationHtml(globalThis.document.body, input, 42, false);
      const output = toStorageHtml(globalThis.document.body, presentation);
      expect(output).toBe(input);
    });
  });

  describe('toPresentationHtml', () => {
    it('returns empty string for null or empty directions', () => {
      expect(toPresentationHtml(globalThis.document.body, null, 1)).toBe('');
      expect(toPresentationHtml(globalThis.document.body, '', 1)).toBe('');
      expect(toPresentationHtml(globalThis.document.body, undefined, 1)).toBe('');
    });

    it.each([
      {
        scenario: 'replaces image sentinels with clickable thumbnail images by default',
        input: 'Step 1: Mix. {{image:pancakes.jpg}} Step 2: Cook.',
        clickable: undefined,
        expected: 'Step 1: Mix. <a href="/uploads/recipes/42/images/pancakes.jpg" target="_blank" rel="noopener noreferrer"><img src="/uploads/recipes/42/images/pancakes.jpg" alt="pancakes.jpg" data-image="pancakes.jpg"></a> Step 2: Cook.',
      },
      {
        scenario: 'replaces image sentinels with plain thumbnail images when makeClickable is false',
        input: 'Step 1: Mix. {{image:pancakes.jpg}} Step 2: Cook.',
        clickable: false,
        expected: 'Step 1: Mix. <img src="/uploads/recipes/42/images/pancakes.jpg" alt="pancakes.jpg" data-image="pancakes.jpg"> Step 2: Cook.',
      },
      {
        scenario: 'handles multiple image sentinels',
        input: '{{image:first.png}} then {{image:second.png}}',
        clickable: false,
        expected: '<img src="/uploads/recipes/42/images/first.png" alt="first.png" data-image="first.png"> then <img src="/uploads/recipes/42/images/second.png" alt="second.png" data-image="second.png">',
      },
    ])('$scenario', ({ input, clickable, expected }) => {
      const output = toPresentationHtml(globalThis.document.body, input, 42, clickable);
      expect(output).toBe(expected);
    });
  });
});
