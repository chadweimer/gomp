import { Extension, Extensions, JSONContent, MarkdownParseHelpers, MarkdownToken, mergeAttributes } from '@tiptap/core';
import Image, { ImageOptions } from '@tiptap/extension-image';
import { Markdown, MarkdownManager } from '@tiptap/markdown';
import StarterKit from '@tiptap/starter-kit';

export interface GompImageOptions extends ImageOptions {
  clickable: boolean;
  resolveImageUrl?: (imageName: string) => string;
}

export interface BaseExtensionsOptions {
  resolveImageUrl?: (imageName: string) => string;
  resizableImages?: boolean;
  clickableImages?: boolean;
  lazyImages?: boolean;
}

type ImageAttributeValue = string | number | null | undefined;

interface GompImageToken extends MarkdownToken {
  isGompImage?: boolean;
  imageName?: string;
  width?: string | null;
  height?: string | null;
  href?: string;
  title?: string;
  text?: string;
}

interface HeadingToken extends MarkdownToken {
  tokens?: MarkdownToken[];
}

interface TextContentToken extends MarkdownToken {
  text?: string;
}

interface TableCellToken {
  tokens?: MarkdownToken[];
  text?: string;
}

interface TableToken extends MarkdownToken {
  header?: TableCellToken[];
  rows?: TableCellToken[][];
}

// Defensive fallbacks for Markdown tokens whose extensions are intentionally disabled in StarterKit
// so neither the static viewer nor the editor crashes or silently drops text.
const HeadingMarkdownFallback = Extension.create({
  name: 'headingMarkdownFallback',
  markdownTokenName: 'heading',
  parseMarkdown(token: HeadingToken, helpers: MarkdownParseHelpers) {
    const content = Array.isArray(token.tokens) ? helpers.parseInline(token.tokens) : [];
    return helpers.createNode('paragraph', undefined, content);
  },
});

const CodespanMarkdownFallback = Extension.create({
  name: 'codespanMarkdownFallback',
  markdownTokenName: 'codespan',
  parseMarkdown(token: TextContentToken, helpers: MarkdownParseHelpers) {
    const text = typeof token.text === 'string' ? token.text : '';
    return text !== '' ? helpers.createTextNode(text) : [];
  },
});

const CodeBlockMarkdownFallback = Extension.create({
  name: 'codeBlockMarkdownFallback',
  markdownTokenName: 'code',
  parseMarkdown(token: TextContentToken, helpers: MarkdownParseHelpers) {
    const raw = typeof token.text === 'string' ? token.text : '';
    const content: JSONContent[] = [];
    for (const [index, line] of raw.split('\n').entries()) {
      if (index > 0) {
        content.push({ type: 'hardBreak' });
      }
      if (line !== '') {
        content.push(helpers.createTextNode(line));
      }
    }
    return helpers.createNode('paragraph', undefined, content);
  },
});

const TableMarkdownFallback = Extension.create({
  name: 'tableMarkdownFallback',
  markdownTokenName: 'table',
  parseMarkdown(token: TableToken, helpers: MarkdownParseHelpers) {
    const rows: TableCellToken[][] = [];
    if (Array.isArray(token.header) && token.header.length > 0) {
      rows.push(token.header);
    }
    if (Array.isArray(token.rows)) {
      rows.push(...token.rows);
    }

    return rows.map((row) => {
      const content: JSONContent[] = [];
      for (const [index, cell] of row.entries()) {
        if (index > 0) {
          content.push(helpers.createTextNode(' | '));
        }
        if (Array.isArray(cell.tokens)) {
          content.push(...helpers.parseInline(cell.tokens));
        } else if (typeof cell.text === 'string' && cell.text !== '') {
          content.push(helpers.createTextNode(cell.text));
        }
      }
      return helpers.createNode('paragraph', undefined, content);
    });
  },
});

function parseDimensionAttr(
  attributes: Record<string, ImageAttributeValue>,
  attrName: 'width' | 'height',
  dataAttrName: 'data-width' | 'data-height'
): Record<string, string> {
  const raw = attributes[attrName] != null && String(attributes[attrName]) !== ''
    ? attributes[attrName]
    : attributes[dataAttrName];
  if (raw == null || String(raw) === '') {
    return {};
  }
  const valueStr = String(raw);
  const styleValue = valueStr.endsWith('%') || valueStr.endsWith('px') ? valueStr : `${valueStr}px`;
  return {
    [dataAttrName]: styleValue,
    style: `${attrName}: ${styleValue}`,
  };
}

export const GompImage = Image.extend<GompImageOptions>({
  addOptions() {
    const parent = this.parent?.();
    return {
      inline: parent?.inline ?? false,
      allowBase64: parent?.allowBase64 ?? false,
      HTMLAttributes: parent?.HTMLAttributes ?? {},
      resize: parent?.resize ?? false,
      clickable: false,
      resolveImageUrl: undefined,
    };
  },

  addAttributes() {
    return {
      ...this.parent?.(),
      'data-image': {
        default: null,
        parseHTML: (element: HTMLElement) => element.dataset.image ?? null,
        renderHTML: (attributes: Record<string, string | null | undefined>) => {
          const dataImage = attributes['data-image'];
          return dataImage != null && dataImage !== '' ? { 'data-image': dataImage } : {};
        },
      },
      width: {
        default: null,
        parseHTML: (element: HTMLElement) => {
          return element.dataset.width != null && element.dataset.width !== '' ? element.dataset.width : element.style.width;
        },
        renderHTML: (attributes: Record<string, ImageAttributeValue>) =>
          parseDimensionAttr(attributes, 'width', 'data-width'),
      },
      height: {
        default: null,
        parseHTML: (element: HTMLElement) => {
          return element.dataset.height != null && element.dataset.height !== '' ? element.dataset.height : element.style.height;
        },
        renderHTML: (attributes: Record<string, ImageAttributeValue>) =>
          parseDimensionAttr(attributes, 'height', 'data-height'),
      },
    };
  },

  parseHTML() {
    return [
      {
        tag: 'img[data-image]',
      },
      {
        tag: 'img[src]',
      },
    ];
  },

  renderHTML({ HTMLAttributes }) {
    const attrs = mergeAttributes(this.options.HTMLAttributes, HTMLAttributes) as Record<string, string | undefined>;
    const dataImage = attrs['data-image'];
    const src = attrs.src;
    if (this.options.clickable && dataImage != null && dataImage !== '' && src != null && src !== '') {
      return ['a', { href: src, target: '_blank', rel: 'noopener noreferrer' }, ['img', attrs]];
    }
    return ['img', attrs];
  },

  markdownTokenizer: {
    name: 'gompImage',
    level: 'inline',
    start: (src: string) => src.indexOf('{{image:'),
    tokenize: (src: string) => {
      const match = /^\{\{image:([^}|]+)(?:\|([^}]+))?\}\}/.exec(src);
      if (match == null) {
        return undefined;
      }

      const imageName = match[1];
      const attrString = match[2];
      let width: string | null = null;
      let height: string | null = null;
      if (attrString != null && attrString !== '') {
        for (const part of attrString.split('|')) {
          const [k, v] = part.split('=');
          if (k === 'width' && v != null && v !== '') {
            width = v;
          }
          if (k === 'height' && v != null && v !== '') {
            height = v;
          }
        }
      }

      return {
        type: 'image',
        raw: match[0],
        imageName,
        width,
        height,
        isGompImage: true,
      };
    },
  },

  parseMarkdown(token: GompImageToken, helpers: MarkdownParseHelpers) {
    if (token.isGompImage === true && token.imageName != null && token.imageName !== '') {
      const src = this.options.resolveImageUrl?.(token.imageName) ?? '';
      return helpers.createNode('image', {
        src,
        alt: token.imageName,
        'data-image': token.imageName,
        ...(token.width != null ? { width: token.width } : {}),
        ...(token.height != null ? { height: token.height } : {}),
      });
    }

    const src = typeof token.href === 'string' ? token.href : '';
    const title = typeof token.title === 'string' ? token.title : undefined;
    const alt = typeof token.text === 'string' ? token.text : undefined;
    return helpers.createNode('image', {
      src,
      title,
      alt,
    });
  },

  renderMarkdown(node: JSONContent) {
    const attrs = node.attrs ?? {};
    const dataImage = attrs['data-image'] as string | null | undefined;
    if (dataImage != null && dataImage !== '') {
      const parts = [`image:${dataImage}`];
      const width = (attrs.width ?? attrs['data-width']) as ImageAttributeValue;
      if (width != null && String(width) !== '') {
        parts.push(`width=${String(width)}`);
      }
      const height = (attrs.height ?? attrs['data-height']) as ImageAttributeValue;
      if (height != null && String(height) !== '') {
        parts.push(`height=${String(height)}`);
      }
      return `{{${parts.join('|')}}}`;
    }

    const src = (attrs.src as string | null | undefined) ?? '';
    const alt = (attrs.alt as string | null | undefined) ?? '';
    const title = (attrs.title as string | null | undefined) ?? '';
    return title !== '' ? `![${alt}](${src} "${title}")` : `![${alt}](${src})`;
  },
});

const configuredMarkedInstances = new WeakSet<object>();

// Disable GFM bare URL/email autolinking during Markdown parsing so migrated plain-text URLs
// (including ones with escaped underscores like '\_') stay plain text instead of broken links.
export function configureMarkdownManager(manager: MarkdownManager): MarkdownManager {
  const markedInstance = manager.instance;
  if (!configuredMarkedInstances.has(markedInstance)) {
    markedInstance.use({
      tokenizer: {
        url: () => undefined,
      },
    });
    configuredMarkedInstances.add(markedInstance);
  }
  return manager;
}

export const GompMarkdown = Markdown.extend({
  addStorage() {
    const storage = this.parent?.();
    if (storage?.manager != null) {
      configureMarkdownManager(storage.manager);
      return storage;
    }
    return {
      manager: configureMarkdownManager(new MarkdownManager({ extensions: [] })),
    };
  },
});

export function createBaseExtensions(options: BaseExtensionsOptions = {}): Extensions {
  return [
    StarterKit.configure({
      code: false,
      codeBlock: false,
      heading: false,
      link: {
        openOnClick: false,
        HTMLAttributes: {
          target: '_blank',
          rel: 'noopener noreferrer',
        },
      },
      trailingNode: false,
    }),
    HeadingMarkdownFallback,
    CodespanMarkdownFallback,
    CodeBlockMarkdownFallback,
    TableMarkdownFallback,
    GompImage.configure({
      inline: true,
      clickable: options.clickableImages === true,
      HTMLAttributes: options.lazyImages === true ? { loading: 'lazy' } : {},
      resize: options.resizableImages === true
        ? {
            enabled: true,
            minWidth: 50,
            minHeight: 50,
            alwaysPreserveAspectRatio: true,
          }
        : false,
      resolveImageUrl: options.resolveImageUrl,
    }),
  ];
}
