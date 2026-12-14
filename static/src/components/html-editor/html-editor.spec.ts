import { fixture, html } from '@open-wc/testing';
import { describe, it, expect, vi } from 'vitest';
import './html-editor';
import { HTMLEditor } from './html-editor';

describe('html-editor', () => {
  const mockImages: { name: string; url: string; thumbUrl: string }[] = [
    {
      name: 'step1.jpg',
      url: '/uploads/recipes/1/images/step1.jpg',
      thumbUrl: '/uploads/recipes/1/thumbs/step1.jpg',
    },
    {
      name: 'step2.png',
      url: '/uploads/recipes/1/images/step2.png',
      thumbUrl: '/uploads/recipes/1/thumbs/step2.png',
    },
  ];

  it('builds and renders default formatting buttons without image button when images is not provided', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor .value=${'Hello world'}></html-editor>`);

    const boldBtn = el.renderRoot.querySelector('ion-button app-icon[name="format_bold"]');
    expect(boldBtn).not.toBeNull();

    const italicBtn = el.renderRoot.querySelector('ion-button app-icon[name="format_italic"]');
    expect(italicBtn).not.toBeNull();

    const underlineBtn = el.renderRoot.querySelector('ion-button app-icon[name="format_underlined"]');
    expect(underlineBtn).not.toBeNull();

    const listIcon = el.renderRoot.querySelector('ion-button app-icon[name="format_list_bulleted"]');
    expect(listIcon).not.toBeNull();

    const imageIcon = el.renderRoot.querySelector('ion-button app-icon[name="image"]');
    expect(imageIcon).toBeNull();

    const picker = el.renderRoot.querySelector('.image-picker-panel');
    expect(picker).toBeNull();
  });

  it('emits valueChanged on blur with markdown', async () => {
    const el = await fixture<HTMLEditor>(
      html`<html-editor .images=${mockImages} .value=${`Step 1: {{image:${mockImages[0].name}}}`}></html-editor>`
    );

    const onValueChanged = vi.fn();
    el.addEventListener('valueChanged', (e: Event) => onValueChanged((e as CustomEvent).detail));

    const outsideEl = document.createElement('div');
    document.body.appendChild(outsideEl);

    el.dispatchEvent(new FocusEvent('focusout', { relatedTarget: outsideEl, bubbles: true }));
    await el.updateComplete;

    expect(onValueChanged).toHaveBeenCalledTimes(1);
    const detail = onValueChanged.mock.calls[0][0] as string;
    expect(detail).toBe(`Step 1: {{image:${mockImages[0].name}}}`);
    outsideEl.remove();
  });

  it('closes panel on blur when focus moves outside', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor .images=${mockImages}></html-editor>`);

    const imageIcon = el.renderRoot.querySelector('ion-button app-icon[name="image"]');
    const imageBtn = imageIcon?.closest('ion-button');
    imageBtn?.click();
    await el.updateComplete;
    expect(el.renderRoot.querySelector('.image-picker-panel')).not.toBeNull();

    const outsideEl = document.createElement('div');
    document.body.appendChild(outsideEl);

    el.dispatchEvent(new FocusEvent('focusout', { relatedTarget: outsideEl, bubbles: true }));
    await el.updateComplete;

    expect(el.renderRoot.querySelector('.image-picker-panel')).toBeNull();
    outsideEl.remove();
  });

  it('delegates focus to editor content when host receives focus', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor></html-editor>`);
    const editor = el.renderRoot.querySelector<HTMLElement>('.tiptap');
    expect(editor).not.toBeNull();

    const focusSpy = vi.spyOn(editor!, 'focus');
    el.focus();
    await el.updateComplete;

    expect(focusSpy).toHaveBeenCalled();
    const ownerDoc = el.renderRoot instanceof ShadowRoot ? el.renderRoot : el.ownerDocument;
    expect(ownerDoc.activeElement).toBe(editor);
  });

  it('does not re-delegate focus when a child element receives focus', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor></html-editor>`);
    const editorToolbar = el.renderRoot.querySelector<HTMLElement>('.editor-toolbar');
    expect(editorToolbar).not.toBeNull();
    const editor = el.renderRoot.querySelector<HTMLElement>('.tiptap');
    expect(editor).not.toBeNull();

    const focusSpy = vi.spyOn(editor!, 'focus');

    editorToolbar?.dispatchEvent(new FocusEvent('focus', { bubbles: true }));
    await el.updateComplete;

    expect(focusSpy).not.toHaveBeenCalled();
  });

  it('does not render image button when images is an empty array', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor .images=${[]}></html-editor>`);
    const imageIcon = el.renderRoot.querySelector('ion-button app-icon[name="image"]');
    expect(imageIcon).toBeNull();
  });

  it('renders image button and toggles image picker panel when images provided', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor .images=${mockImages}></html-editor>`);

    const imageIcon = el.renderRoot.querySelector('ion-button app-icon[name="image"]');
    expect(imageIcon).not.toBeNull();

    const imageBtn = imageIcon?.closest('ion-button');
    imageBtn?.click();
    await el.updateComplete;

    const picker = el.renderRoot.querySelector('.image-picker-panel');
    expect(picker).not.toBeNull();

    // Clicking again closes panel
    imageBtn?.click();
    await el.updateComplete;
    expect(el.renderRoot.querySelector('.image-picker-panel')).toBeNull();
  });

  it('inserts image when an image is selected', async () => {
    const el = await fixture<HTMLEditor>(
      html`<html-editor .images=${mockImages} .value=${'Instructions'}></html-editor>`
    );

    const imageBtn = el.renderRoot.querySelector('ion-button app-icon[name="image"]')?.closest('ion-button');
    imageBtn?.click();
    await el.updateComplete;

    let picker = el.renderRoot.querySelector('.image-picker-panel');
    const items = picker?.querySelectorAll('ion-button');
    items?.[0]?.click();
    await el.updateComplete;

    // Picker should be closed
    picker = el.renderRoot.querySelector('.image-picker-panel');
    expect(picker).toBeNull();

    // Editor content should contain the image tag
    const editorContent = el.renderRoot.querySelector('.editor-content');
    const img = editorContent?.querySelector('img[data-image]');
    expect(img).not.toBeNull();
    expect(img?.getAttribute('src')).toBe(mockImages[0].url);
    expect(img?.getAttribute('alt')).toBe(mockImages[0].name);
    expect(img?.getAttribute('data-image')).toBe(mockImages[0].name);

    // Markdown output should contain the image token
    const currentValue = el.getCleanMarkdown();
    expect(currentValue).toContain(`{{image:${mockImages[0].name}}}`);
  });

  it('toggles link panel and creates a link', async () => {
    const el = await fixture<HTMLEditor>(
      html`<html-editor .value=${'Click here'}></html-editor>`
    );

    const linkBtn = el.renderRoot.querySelector<HTMLIonButtonElement>('ion-button[title="Hyperlink"]');
    expect(linkBtn).not.toBeNull();

    linkBtn?.click();
    await el.updateComplete;

    const panel = el.renderRoot.querySelector('.link-panel');
    expect(panel).not.toBeNull();

    const input = panel?.querySelector<HTMLIonInputElement>('.link-input');
    expect(input).not.toBeNull();
    input!.value = 'https://example.com';
    input?.dispatchEvent(new CustomEvent('ionInput', { detail: { value: 'https://example.com' } }));
    await el.updateComplete;

    const applyBtn = panel?.querySelector<HTMLIonButtonElement>('ion-button');
    applyBtn?.click();
    await el.updateComplete;

    expect(el.renderRoot.querySelector('.link-panel')).toBeNull();
  });

  it('renders image with data-image and data-height attributes using GompImage', async () => {
    const el = await fixture<HTMLEditor>(
      html`<html-editor
        .images=${mockImages}
        .value=${`Step 1: {{image:${mockImages[0].name}|height=250px}}`}
      ></html-editor>`
    );

    const img = el.renderRoot.querySelector<HTMLImageElement>('.editor-content img');
    expect(img).not.toBeNull();
    expect(img?.getAttribute('src')).toBe(mockImages[0].url);
    expect(img?.dataset.image).toBe(mockImages[0].name);
    expect(img?.dataset.height).toBe('250px');
    expect(img?.style.height).toBe('250px');
    expect(el.getCleanMarkdown()).toBe(`Step 1: {{image:${mockImages[0].name}|height=250px}}`);
  });

  it('uses empty src when images array does not contain referenced image', async () => {
    const el = await fixture<HTMLEditor>(
      html`<html-editor .value=${'Step 1: {{image:photo_1.jpg}}'}></html-editor>`
    );

    const img = el.renderRoot.querySelector<HTMLImageElement>('.editor-content img');
    expect(img).not.toBeNull();
    expect(img?.getAttribute('src')).toBeNull();
    expect(img?.dataset.image).toBe('photo_1.jpg');
    expect(el.getCleanMarkdown()).toBe('Step 1: {{image:photo_1.jpg}}');
  });

  it('renders formatting buttons in slot="start" and utility buttons in slot="end"', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor></html-editor>`);
    const startButtons = el.renderRoot.querySelector('ion-buttons[slot="start"]');
    expect(startButtons).not.toBeNull();

    const utilityButtons = el.renderRoot.querySelector('ion-buttons[slot="end"]');
    expect(utilityButtons).not.toBeNull();

    const buttons = utilityButtons?.querySelectorAll('ion-button');
    expect(buttons).toHaveLength(2);

    const invisIcon = buttons?.[0].querySelector('app-icon[name="space_bar"]');
    expect(invisIcon).not.toBeNull();
    expect(buttons?.[0].getAttribute('title')).toBe('Invisible characters');

    const helpIcon = buttons?.[1].querySelector('app-icon[name="help"]');
    expect(helpIcon).not.toBeNull();
    expect(buttons?.[1].getAttribute('title')).toBe('Keyboard shortcuts');
  });

  it('toggles help panel open and closed via help button', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor></html-editor>`);

    const helpBtn = el.renderRoot.querySelector<HTMLIonButtonElement>('ion-button[title="Keyboard shortcuts"]');
    expect(helpBtn).not.toBeNull();

    expect(el.renderRoot.querySelector('.help-panel')).toBeNull();

    helpBtn?.click();
    await el.updateComplete;

    let helpPanel = el.renderRoot.querySelector('.help-panel');
    expect(helpPanel).not.toBeNull();

    const shortcutDescs = helpPanel?.querySelectorAll('.shortcut-desc');
    expect(shortcutDescs && shortcutDescs.length > 0).toBe(true);

    const shortcutKeys = helpPanel?.querySelectorAll('.shortcut-keys');
    expect(shortcutKeys && shortcutKeys.length > 0).toBe(true);

    expect(shortcutDescs?.length).toEqual(shortcutKeys?.length);

    helpBtn?.click();
    await el.updateComplete;

    helpPanel = el.renderRoot.querySelector('.help-panel');
    expect(helpPanel).toBeNull();
  });

  it('closes help panel when pressing Escape key', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor></html-editor>`);

    const helpBtn = el.renderRoot.querySelector<HTMLIonButtonElement>('ion-button[title="Keyboard shortcuts"]');
    helpBtn?.click();
    await el.updateComplete;

    expect(el.renderRoot.querySelector('.help-panel')).not.toBeNull();

    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await el.updateComplete;

    expect(el.renderRoot.querySelector('.help-panel')).toBeNull();
  });

  it('closes other panels when help panel is opened and vice versa', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor .images=${mockImages}></html-editor>`);

    const helpBtn = el.renderRoot.querySelector<HTMLIonButtonElement>('ion-button[title="Keyboard shortcuts"]');
    const imageBtn = el.renderRoot.querySelector('ion-button app-icon[name="image"]')?.closest<HTMLIonButtonElement>('ion-button');
    const linkBtn = el.renderRoot.querySelector<HTMLIonButtonElement>('ion-button[title="Hyperlink"]');

    // Open image picker
    imageBtn?.click();
    await el.updateComplete;
    expect(el.renderRoot.querySelector('.image-picker-panel')).not.toBeNull();

    // Open help panel -> image picker should close
    helpBtn?.click();
    await el.updateComplete;
    expect(el.renderRoot.querySelector('.help-panel')).not.toBeNull();
    expect(el.renderRoot.querySelector('.image-picker-panel')).toBeNull();

    // Open link panel -> help panel should close
    linkBtn?.click();
    await el.updateComplete;
    expect(el.renderRoot.querySelector('.link-panel')).not.toBeNull();
    expect(el.renderRoot.querySelector('.help-panel')).toBeNull();
  });

  it('closes help panel on blur when focus moves outside the component', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor></html-editor>`);

    const helpBtn = el.renderRoot.querySelector<HTMLIonButtonElement>('ion-button[title="Keyboard shortcuts"]');
    helpBtn?.click();
    await el.updateComplete;
    expect(el.renderRoot.querySelector('.help-panel')).not.toBeNull();

    const outsideEl = document.createElement('div');
    document.body.appendChild(outsideEl);

    el.dispatchEvent(new FocusEvent('focusout', { relatedTarget: outsideEl, bubbles: true }));
    await el.updateComplete;

    expect(el.renderRoot.querySelector('.help-panel')).toBeNull();
    outsideEl.remove();
  });

  it('returns clean Markdown from getCleanMarkdown()', async () => {
    const el = await fixture<HTMLEditor>(html`<html-editor .value=${'**Initial** <u>text</u>'}></html-editor>`);
    const val = el.getCleanMarkdown();
    expect(val).toBe('**Initial** <u>text</u>');
  });

  it('loads Markdown with headings, code, and tables defensively without throwing', async () => {
    const md = [
      '# **Title**',
      '',
      'Use `foo` here',
      '',
      '```',
      'line 1',
      '```',
      '',
      '| Item | Qty |',
      '| --- | --- |',
      '| Flour | 1 cup |',
    ].join('\n');

    const el = await fixture<HTMLEditor>(html`<html-editor .value=${md}></html-editor>`);
    const out = el.getCleanMarkdown();
    expect(out).toContain('**Title**');
    expect(out).toContain('Use foo here');
    expect(out).toContain('line 1');
    expect(out).toContain('Flour | 1 cup');
  });

  it('loads migrated bare URLs with escaped underscores as plain text', async () => {
    const el = await fixture<HTMLEditor>(
      html`<html-editor .value=${'See https://en.wikipedia.org/wiki/Chocolate\\_chip\\_cookie.'}></html-editor>`,
    );

    const editorContent = el.renderRoot.querySelector('.editor-content');
    expect(editorContent?.querySelector('a')).toBeNull();
    expect(editorContent?.textContent).toContain('https://en.wikipedia.org/wiki/Chocolate_chip_cookie.');
  });
});
