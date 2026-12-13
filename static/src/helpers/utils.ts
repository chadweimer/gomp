import { createGesture, GestureDetail } from '@ionic/core';
import DOMPurify from 'dompurify';
import { Marked, Token, Tokens, TokensList } from 'marked';
import { AccessLevel, User, YesNoAny } from './schema.gen';
import { SwipeDirection } from '../models';

export interface ComponentWithActivatedCallback {
  activatedCallback?: () => Promise<void>;
}

export function isNullOrEmpty(val: string | null | undefined): val is '' | null | undefined {
  return val == null || val === '';
}

export function formatDate(date: string | Date | null | undefined) {
  if (date == null) {
    return '';
  }

  if (typeof date === 'string') {
    date = new Date(date);
  }

  const userLocale = navigator.languages?.length > 0
    ? navigator.languages[0]
    : navigator.language;
  return date.toLocaleString(userLocale, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function isAuthorized(user: User | null | undefined, accessLevel: AccessLevel) {
  if (user == null) {
    return false;
  }

  switch (accessLevel) {
    case AccessLevel.Admin:
      return user.accessLevel === AccessLevel.Admin;
    case AccessLevel.Editor:
      return user.accessLevel === AccessLevel.Editor || user.accessLevel === AccessLevel.Admin;
    case AccessLevel.Viewer:
      return user.accessLevel === AccessLevel.Viewer || user.accessLevel === AccessLevel.Editor || user.accessLevel === AccessLevel.Admin;
    default:
      return false;
  }
}

export async function redirect(route: string) {
  const router = document.querySelector<HTMLIonRouterElement>('ion-router');
  await router?.push(route);
}

export function insertSpacesBetweenWords(val: string | null | undefined) {
  if (val == null) {
    return '';
  }

  return val.replace(/([A-Z])/g, ' $1').trim();
}

export function enumKeyFromValue(keys: Record<string, string>, val: string | null | undefined) {
  if (val == null) {
    return '';
  }

  return Object.keys(keys).find(key => keys[key] === val);
}

export function toYesNoAny(value: boolean | null) {
  switch (value) {
    case true:
      return YesNoAny.Yes;

    case false:
      return YesNoAny.No;

    default:
      return YesNoAny.Any;
  }
}

export function fromYesNoAny(value: YesNoAny) {
  switch (value) {
    case YesNoAny.Yes:
      return true;

    case YesNoAny.No:
      return false;

    default:
      return null;
  }
}

export function createSwipeGesture(el: HTMLElement, handler: (swipe: SwipeDirection) => void) {
  return createGesture({
    el: el,
    threshold: 30,
    gestureName: 'swipe',
    canStart: detail => {
      // 1. Prevent tab swipe if the touch started on or inside an ion-item-sliding
      const path = typeof detail.event?.composedPath === 'function' ? detail.event.composedPath() : [];
      const isInsideSlidingItem = path.some(
        node => node instanceof HTMLElement && node.tagName.toLowerCase() === 'ion-item-sliding'
      );
      if (isInsideSlidingItem) {
        return false;
      }
      // 2. Prevent tab swipe if any ion-item-sliding is currently open (swiped open)
      const hasOpenSlidingItem = document.querySelector(
        'ion-item-sliding.item-sliding-active-slide, ion-item-sliding.item-sliding-active-options-end, ion-item-sliding.item-sliding-active-options-start'
      ) != null;
      if (hasOpenSlidingItem) {
        return false;
      }
      return true;
    },
    onEnd: e => {
      const swipe = getSwipe(e);
      if (isNullOrEmpty(swipe)) return;

      handler(swipe);
    }
  });
}

function getSwipe(e: GestureDetail): SwipeDirection | undefined {
  if (Math.abs(e.velocityX) < 0.1) {
    return undefined;
  }

  if (e.deltaX < 0) {
    return SwipeDirection.Left;
  }

  return SwipeDirection.Right;
}

async function getActiveComponent(router: HTMLIonRouterOutletElement | HTMLIonTabsElement) {
  const routeId = await router.getRouteId();
  if (routeId == null) {
    return undefined;
  }

  if ('getTab' in router) {
    const tab = await router.getTab(routeId.id);
    if (tab?.component != null) {
      if (tab.component instanceof HTMLElement) {
        return tab.component;
      } else if (typeof tab.component === 'string') {
        return tab.querySelector(tab.component);
      }
    }
  }

  const el = routeId.element;
  if (el?.tagName === 'ION-ROUTER-OUTLET') {
    return getActiveComponent(el as HTMLIonRouterOutletElement);
  }

  return el;
}

export async function sendActivatedCallback(router: HTMLIonRouterOutletElement | HTMLIonTabsElement) {
  // Let the current page know it's being deactivated
  const el = await getActiveComponent(router) as ComponentWithActivatedCallback | null | undefined;
  if (el != null) {
    await el.activatedCallback?.();
  }
}

const ALLOWED_STYLE_PROPERTIES = new Set(['width', 'height']);

DOMPurify.addHook('uponSanitizeAttribute', (_node, data) => {
  if (data.attrName === 'style') {
    const style = data.attrValue ?? '';
    const safeProps = style
      .split(';')
      .map(s => s.trim())
      .filter(s => {
        const [prop, val] = s.split(':').map(p => p.trim().toLowerCase());
        if (!prop || !val) return false;
        if (!ALLOWED_STYLE_PROPERTIES.has(prop)) return false;
        if (val.includes('url(') || val.includes('javascript:') || val.includes('expression')) return false;
        return true;
      });
    data.attrValue = safeProps.join('; ');
    if (!data.attrValue) {
      data.keepAttr = false;
    }
  }
});

export function sanitizeHTML(html: string) {
  // Sanitize the HTML using DOMPurify to prevent XSS attacks while allowing safe formatting.
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS: [
      'b', 'i', 'u', 's', 'del', 'strong', 'em',
      'p', 'ul', 'ol', 'li', 'br', 'blockquote', 'hr',
      'span', 'a', 'img', 'div',
    ],
    ALLOWED_ATTR: ['href', 'target', 'rel', 'src', 'alt', 'data-image', 'data-width', 'data-height', 'class', 'style', 'loading'],
    ALLOW_DATA_ATTR: true,
  });
}

function findTrailingBlankLinesStart(raw: string): number {
  let i = raw.length;
  let newlineCount = 0;

  while (i > 0) {
    const ch = raw[i - 1];
    if (ch === '\n') {
      newlineCount++;
      i--;
    } else if (ch === ' ' || ch === '\t' || ch === '\r' || /\s/.test(ch)) {
      i--;
    } else {
      break;
    }
  }

  if (newlineCount < 2) {
    return -1;
  }

  while (i < raw.length && raw[i] !== '\n') {
    i++;
  }
  return i;
}

function extractAbsorbedBlankLines(tokens: Token[]): Token[] {
  return tokens.flatMap((token, index) => {
    if (token.type === 'space' || tokens[index + 1]?.type === 'space') {
      return [token];
    }

    const raw = token.raw ?? '';
    const startIndex = findTrailingBlankLinesStart(raw);
    if (startIndex < 0) {
      return [token];
    }

    return [
      { ...token, raw: raw.slice(0, startIndex) },
      { type: 'space', raw: raw.slice(startIndex) },
    ];
  });
}

function expandBlankLineParagraphs(tokens: Token[] | TokensList): Token[] | TokensList {
  const normalized = extractAbsorbedBlankLines(tokens);
  const nonSpaceIndexes: number[] = [];
  for (let i = 0; i < normalized.length; i++) {
    if (normalized[i].type !== 'space') {
      nonSpaceIndexes.push(i);
    }
  }

  let prevNonSpaceIndex = -1;
  let nextPointer = 0;
  const expanded = normalized.flatMap((token, index) => {
    while (nextPointer < nonSpaceIndexes.length && nonSpaceIndexes[nextPointer] < index) {
      prevNonSpaceIndex = nonSpaceIndexes[nextPointer];
      nextPointer++;
    }

    if (token.type !== 'space') {
      return [token];
    }

    const nextNonSpaceIndex = nonSpaceIndexes[nextPointer] ?? -1;
    const separatorCount = ((token.raw ?? '').replaceAll('\r\n', '\n').match(/\n\n/g) ?? []).length;
    const emptyParagraphCount = Math.max(
      separatorCount - (prevNonSpaceIndex === -1 || nextNonSpaceIndex === -1 ? 0 : 1),
      0
    );

    if (emptyParagraphCount === 0) {
      return [token];
    }

    return Array.from({ length: emptyParagraphCount }, (): Tokens.Paragraph => ({
      type: 'paragraph',
      raw: '',
      text: '',
      tokens: [],
    }));
  });

  if ('links' in tokens) {
    return Object.assign(expanded, { links: tokens.links });
  }
  return expanded;
}

export function markdownToHtml(
  host: Element,
  value: string | null | undefined,
  recipeId: number | null | undefined,
  clickable = true
): string {
  if (isNullOrEmpty(value)) {
    return '';
  }

  const markedInstance = new Marked();
  const defaultRenderer = new markedInstance.Renderer();

  markedInstance.use({
    hooks: {
      processAllTokens(tokens) {
        return expandBlankLineParagraphs(tokens);
      },
    },
    renderer: {
      link(token: Tokens.Link) {
        const rendered = defaultRenderer.link.call(this, token);
        return rendered.replace(/^<a /, '<a target="_blank" rel="noopener noreferrer" ');
      },
    },
    extensions: [
      {
        name: 'gompImage',
        level: 'inline',
        start: (src: string) => src.indexOf('{{image:'),
        tokenizer: (src: string) => {
          const match = /^\{\{image:([^}|]+)(?:\|([^}]+))?\}\}/.exec(src);
          if (match == null) {
            return undefined;
          }
          return {
            type: 'gompImage',
            raw: match[0],
            imageName: match[1],
            attrString: match[2],
          };
        },
        renderer: (token: Tokens.Generic) => {
          const imageName = token.imageName as string;
          const attrString = token.attrString as string | undefined;
          const url = getRecipeImageUrl(recipeId, imageName);

          let width: string | null = null;
          let height: string | null = null;
          if (!isNullOrEmpty(attrString)) {
            for (const part of attrString.split('|')) {
              const [k, v] = part.split('=');
              if (k === 'width' && !isNullOrEmpty(v)) {
                width = v;
              }
              if (k === 'height' && !isNullOrEmpty(v)) {
                height = v;
              }
            }
          }

          const img = createImageElement(host, imageName, url, width, height);
          const template = host.ownerDocument.createElement('template');
          if (!clickable) {
            template.content.appendChild(img);
          } else {
            const a = host.ownerDocument.createElement('a');
            a.href = url;
            a.target = '_blank';
            a.relList.add('noopener', 'noreferrer');
            a.appendChild(img);
            template.content.appendChild(a);
          }
          return template.innerHTML;
        },
      },
    ],
  });

  return sanitizeHTML(markedInstance.parse(value, { async: false }));
}

export function createImageElement(
  host: Element,
  imageName: string,
  src: string,
  width: string | null | undefined,
  height: string | null | undefined
): HTMLImageElement {
  const img = host.ownerDocument.createElement('img');
  img.loading = 'lazy';
  img.src = src;
  img.alt = imageName;
  img.dataset.image = imageName;
  if (!isNullOrEmpty(width)) {
    const normalizedWidth = width.endsWith('%') || width.endsWith('px') ? width : `${width}px`;
    img.dataset.width = normalizedWidth;
    img.style.width = normalizedWidth;
  }
  if (!isNullOrEmpty(height)) {
    const normalizedHeight = height.endsWith('%') || height.endsWith('px') ? height : `${height}px`;
    img.dataset.height = normalizedHeight;
    img.style.height = normalizedHeight;
  }
  return img;
}

export function scaleValue(value: number | null | undefined, divider: number, decimalPlaces: number) {
  return ((value ?? 0) / divider).toFixed(decimalPlaces);
}

export function getRecipeImageUrl(recipeId: number | null | undefined, imageName: string | null | undefined) {
  if (recipeId == null || imageName == null) {
    return '';
  }

  const encodedName = encodeURIComponent(imageName);
  return `/uploads/recipes/${recipeId}/images/${encodedName}`;
}

export function getRecipeThumbnailUrl(recipeId: number | null | undefined, imageName: string | null | undefined) {
  if (recipeId == null || imageName == null) {
    return '';
  }

  const encodedName = encodeURIComponent(imageName);
  return `/uploads/recipes/${recipeId}/thumbs/${encodedName}`;
}

export async function trap<T>(op: () => Promise<T>, failVal: T): Promise<T> {
  try {
    return await op();
  } catch (ex) {
    console.error(ex);
    return failVal;
  }
}

export function getAllShadowParents(el: Element): ShadowRoot[] {
  const shadows: ShadowRoot[] = [];
  let rootNode = el.getRootNode();
  while (rootNode instanceof ShadowRoot) {
    shadows.push(rootNode);
    rootNode = rootNode.host.getRootNode();
  }
  return shadows;
}

export function emit<T>(el: HTMLElement, type: string, detail: T) {
  el.dispatchEvent(new CustomEvent(type, {
    detail: detail,
    bubbles: true,
    composed: true,
  }));
}
