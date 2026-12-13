import { Extensions, JSONContent, MarkdownParseHelpers, MarkdownToken, mergeAttributes } from '@tiptap/core';
import Image, { ImageOptions } from '@tiptap/extension-image';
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
