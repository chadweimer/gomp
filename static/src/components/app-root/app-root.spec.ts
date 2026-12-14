import { fixture, html } from '@open-wc/testing';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { fetchMocker } from '../../../vitest.setup';
import { api } from '../../helpers/api';
import { AccessLevel, AppConfiguration, AppInfo, SearchFilter, SortBy, SortDir, User } from '../../helpers/schema.gen';
import { getDefaultSearchFilter, SearchViewMode } from '../../models';
import { clearTestStorage } from '../../testing/context-helpers';
import './app-root';
import type { AppRoot } from './app-root';
import { ReactiveElement } from 'lit';

describe('app-root', () => {
  const originalFetch = globalThis.fetch;
  let routerEl: HTMLIonRouterElement;

  function setCurrentUser(user?: User) {
    if (user) {
      localStorage.setItem('currentUser', JSON.stringify(user));
    } else {
      localStorage.removeItem('currentUser');
    }
  }

  function setSearchFilter(filter: SearchFilter) {
    sessionStorage.setItem('searchFilter', JSON.stringify(filter));
  }

  const mockInfo: AppInfo = {
    copyright: '© 2026 My Recipe App',
    version: '1.0.0',
  };
  const mockConfig: AppConfiguration = {
    title: 'My Recipe App',
  };

  beforeEach(() => {
    fetchMocker.resetMocks();
    clearTestStorage();

    routerEl = document.createElement('ion-router');
    routerEl.push = vi.fn().mockResolvedValue(true);
    document.body.appendChild(routerEl);

    fetchMocker.mockResponse((req: Request) => {
      if (req.url.match(/\/app\/info$/)) {
        return {
          status: 200,
          body: JSON.stringify(mockInfo),
        };
      }
      if (req.url.match(/\/app\/configuration$/)) {
        return {
          status: 200,
          body: JSON.stringify(mockConfig),
        };
      }
      return {
        status: 404,
      };
    });
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    fetchMocker.resetMocks();
    clearTestStorage();
    routerEl?.remove();
    vi.restoreAllMocks();
  });

  it('mounts and renders the component', async () => {
    const el = await fixture<AppRoot>(html`<app-root></app-root>`);
    expect(el).not.toBeNull();
    expect(el.renderRoot.querySelector('ion-app')).not.toBeNull();
  });

  it('loads and applies application configuration on mount', async () => {
    const el = await fixture<AppRoot>(html`<app-root></app-root>`);
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(el.configCtx.info).toEqual(mockInfo);
    expect(el.configCtx.config).toEqual(mockConfig);
    expect(document.title).toBe(mockConfig.title);
  });

  describe('authorization and navigation rendering', () => {
    it('disables searchbars and filter buttons, and hides toolbar buttons when user is not authenticated', async () => {
      setCurrentUser(undefined);
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      expect(el.renderRoot.querySelector('ion-menu-button')).not.toBeNull();
      expect(el.renderRoot.querySelector('#toolbar-menu')).not.toBeNull();
      expect(el.renderRoot.querySelectorAll('#toolbar-menu ion-button')).toHaveLength(0);

      const searchbars = el.renderRoot.querySelectorAll('ion-searchbar');
      expect(searchbars).toHaveLength(2);
      searchbars.forEach(searchbar => {
        expect(searchbar.hasAttribute('disabled') || searchbar.disabled).toBeTruthy();
      });

      const searchMenuButtons = el.renderRoot.querySelectorAll('ion-button app-icon[name="manage_search"]');
      expect(searchMenuButtons).toHaveLength(2);
      searchMenuButtons.forEach(icon => {
        const btn = icon.closest('ion-button');
        expect(btn?.hasAttribute('disabled') || btn?.disabled).toBeTruthy();
      });
    });

    it('renders only Home link in the side menu when user is not authenticated', async () => {
      setCurrentUser(undefined);
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const homeLink = el.renderRoot.querySelector('ion-item[href="/"]');
      expect(homeLink).not.toBeNull();

      expect(el.renderRoot.querySelector('ion-item[href="/recipes"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/tags"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/settings"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/settings/preferences"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/settings/searches"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/settings/security"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin/configuration"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin/users"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin/maintenance"]')).toBeNull();

      const logoutItem = Array.from(el.renderRoot.querySelectorAll('ion-item')).find((item) =>
        item.textContent?.includes('Logout')
      );
      expect(logoutItem).toBeDefined();
    });

    it('shows menu button, enabled searchbars, and toolbar links when user is authenticated', async () => {
      setCurrentUser({ id: 1, username: 'testuser', accessLevel: AccessLevel.Viewer });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      expect(el.renderRoot.querySelector('ion-menu-button')).not.toBeNull();
      expect(el.renderRoot.querySelector('#toolbar-menu')).not.toBeNull();
      expect(el.renderRoot.querySelectorAll('#toolbar-menu ion-button').length).toBeGreaterThan(0);

      const searchbars = el.renderRoot.querySelectorAll('ion-searchbar');
      expect(searchbars).toHaveLength(2);
      searchbars.forEach(searchbar => {
        expect(searchbar.hasAttribute('disabled')).toBe(false);
      });

      const searchMenuButtons = el.renderRoot.querySelectorAll('ion-button app-icon[name="manage_search"]');
      expect(searchMenuButtons).toHaveLength(2);
      searchMenuButtons.forEach(icon => {
        const btn = icon.closest('ion-button');
        expect(btn?.hasAttribute('disabled')).toBe(false);
      });
    });

    it('renders viewer navigation and hides admin links for Viewer users', async () => {
      setCurrentUser({ id: 1, username: 'testuser', accessLevel: AccessLevel.Viewer });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      (el as unknown as { totalRecipeCount?: number; totalTagsCount?: number }).totalRecipeCount = 42;
      (el as unknown as { totalRecipeCount?: number; totalTagsCount?: number }).totalTagsCount = 43;
      el.requestUpdate();
      await el.updateComplete;

      expect(el.renderRoot.querySelector('ion-menu-button')).not.toBeNull();
      expect(el.renderRoot.querySelector('ion-searchbar')).not.toBeNull();

      const homeLink = el.renderRoot.querySelector('ion-item[href="/"]');
      expect(homeLink).not.toBeNull();

      const recipesLink = el.renderRoot.querySelector('ion-item[href="/recipes"]');
      expect(recipesLink).not.toBeNull();
      expect(recipesLink?.textContent).toContain('42');

      const tagsLink = el.renderRoot.querySelector('ion-item[href="/tags"]');
      expect(tagsLink).not.toBeNull();
      expect(tagsLink?.textContent).toContain('43');

      const settingsLink = el.renderRoot.querySelector('ion-item[href="/settings"]');
      expect(settingsLink).not.toBeNull();

      const adminLink = el.renderRoot.querySelector('ion-item[href="/admin"]');
      expect(adminLink).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin/configuration"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin/users"]')).toBeNull();
      expect(el.renderRoot.querySelector('ion-item[href="/admin/maintenance"]')).toBeNull();

      const preferencesLink = el.renderRoot.querySelector('ion-item[href="/settings/preferences"]');
      expect(preferencesLink).not.toBeNull();
      expect(preferencesLink?.classList).toContain('child-link');
      expect(settingsLink?.classList).not.toContain('child-link');
    });

    it('renders admin links and child routes for Admin users', async () => {
      setCurrentUser({ id: 2, username: 'adminuser', accessLevel: AccessLevel.Admin });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const adminLink = el.renderRoot.querySelector('ion-item[href="/admin"]');
      expect(adminLink).not.toBeNull();
      expect(adminLink?.classList).not.toContain('child-link');

      const adminConfigLink = el.renderRoot.querySelector('ion-item[href="/admin/configuration"]');
      expect(adminConfigLink).not.toBeNull();
      expect(adminConfigLink?.classList).toContain('child-link');

      const adminUsersLink = el.renderRoot.querySelector('ion-item[href="/admin/users"]');
      expect(adminUsersLink).not.toBeNull();
      expect(adminUsersLink?.classList).toContain('child-link');

      const adminMaintenanceLink = el.renderRoot.querySelector('ion-item[href="/admin/maintenance"]');
      expect(adminMaintenanceLink).not.toBeNull();
      expect(adminMaintenanceLink?.classList).toContain('child-link');
    });

    it('preserves component classes (e.g. hydrated) when toggling pageTitle active state', async () => {
      setCurrentUser({
        id: 1,
        username: 'viewer',
        accessLevel: AccessLevel.Viewer,
      });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);

      const homeItem = el.renderRoot.querySelector<HTMLElement>('ion-item[href="/"]')!;
      expect(homeItem).not.toBeNull();

      homeItem.classList.add('hydrated', 'item', 'md');

      el.pageTitle = 'Home';
      await el.updateComplete;

      expect(homeItem.classList).toContain('active');
      expect(homeItem.classList).toContain('hydrated');
      expect(homeItem.classList).toContain('item');
      expect(homeItem.classList).toContain('md');

      el.pageTitle = 'Recipes';
      await el.updateComplete;

      expect(homeItem.classList).not.toContain('active');
      expect(homeItem.classList).toContain('hydrated');
      expect(homeItem.classList).toContain('item');
      expect(homeItem.classList).toContain('md');
    });
  });

  describe('route guards', () => {
    it.each([
      {
        scenario: 'unauthenticated user accessing guarded route',
        user: undefined,
        routeUrl: '/',
        expected: { redirect: '/login' },
      },
      {
        scenario: 'authenticated user accessing guarded route',
        user: { id: 1, username: 'testuser', accessLevel: AccessLevel.Viewer },
        routeUrl: '/',
        expected: true,
      },
      {
        scenario: 'non-admin user accessing admin route',
        user: { id: 1, username: 'viewer', accessLevel: AccessLevel.Viewer },
        routeUrl: '/admin',
        expected: { redirect: '/' },
      },
      {
        scenario: 'admin user accessing admin route',
        user: { id: 2, username: 'admin', accessLevel: AccessLevel.Admin },
        routeUrl: '/admin',
        expected: true,
      },
    ])('evaluates beforeEnter guard correctly for $scenario', async ({ user, routeUrl, expected }) => {
      setCurrentUser(user);
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const route = el.renderRoot.querySelector<HTMLIonRouteElement>(`ion-route[url="${routeUrl}"]`);
      expect(route).not.toBeNull();
      expect(typeof route?.beforeEnter).toBe('function');

      const result = route?.beforeEnter?.();
      expect(result).toEqual(expected);
    });
  });

  describe('fetch 401 interceptor', () => {
    it('triggers logout and clears state when an API returns 401', async () => {
      setCurrentUser({ id: 1, username: 'user', accessLevel: AccessLevel.Viewer });

      fetchMocker.mockResponse((req: Request) => {
        if (req.url.match(/\/app\/info$/)) {
          return { status: 200, body: JSON.stringify(mockInfo) };
        }
        if (req.url.match(/\/app\/configuration$/)) {
          return { status: 200, body: JSON.stringify(mockConfig) };
        }
        if (req.url.match(/\/users\/current\/settings$/)) {
          return { status: 401 };
        }
        if (req.url.match(/\/auth$/) && req.method === 'DELETE') {
          return { status: 200, body: '' };
        }
        return { status: 404 };
      });

      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      expect(el).toBeDefined();

      // Trigger a request that returns 401
      const { response } = await api.client.GET('/users/current/settings');
      expect(response.status).toBe(401);
      await new Promise((r) => setTimeout(r, 50));

      // State should be cleared and redirect triggered
      expect(el.userCtx.user).toBeUndefined();
      expect(routerEl.push).toHaveBeenCalledWith('/login');
    });
  });

  describe('spinner indicators', () => {
    afterEach(() => {
      api.loading$.next(0);
    });

    it('renders spinner when operations are loading', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      api.loading$.next(2);
      await el.updateComplete;

      const spinner = el.renderRoot.querySelector('ion-spinner');
      expect(spinner).not.toBeNull();
      expect(spinner?.getAttribute('name')).toBe('bubbles');
    });

    it('does not render spinner when nothing is loading', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      api.loading$.next(0);
      await el.updateComplete;

      const spinner = el.renderRoot.querySelector('ion-spinner');
      expect(spinner).toBeNull();
    });
  });

  describe('search bar interactions', () => {
    beforeEach(() => {
      setCurrentUser({ id: 1, username: 'testuser', accessLevel: AccessLevel.Viewer });

      fetchMocker.mockResponse((req: Request) => {
        if (req.url.match(/\/app\/info$/)) {
          return { status: 200, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(mockInfo) };
        }
        if (req.url.match(/\/app\/configuration$/)) {
          return { status: 200, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(mockConfig) };
        }
        if (req.url.includes('/recipes')) {
          return {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ total: 0, recipes: [] }),
          };
        }
        if (req.url.includes('/tags')) {
          return {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ total: 0, tags: [] }),
          };
        }
        return { status: 404 };
      });
    });

    it('ignores search input and filter clicks when user is unauthenticated', async () => {
      setCurrentUser(undefined);
      const initialFilter = { ...getDefaultSearchFilter() };
      setSearchFilter(initialFilter);

      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const searchbar = el.renderRoot.querySelector<HTMLIonSearchbarElement>('ion-searchbar');
      expect(searchbar).not.toBeNull();
      if (searchbar) {
        searchbar.value = 'pasta';
        searchbar.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      }

      expect(el.searchCtx.filter).toEqual(initialFilter);
      expect(routerEl.push).not.toHaveBeenCalled();

      searchbar?.dispatchEvent(new CustomEvent('ionClear', { bubbles: true }));
      expect(el.searchCtx.filter).toEqual(initialFilter);
      expect(routerEl.push).not.toHaveBeenCalled();

      const resetItem = Array.from(
        el.renderRoot.querySelectorAll<HTMLIonItemElement>('#search-menu-popover ion-item')
      ).find((item) => item.textContent?.includes('Reset Search'));
      expect(resetItem).toBeDefined();
      resetItem?.click();
      expect(el.searchCtx.filter).toEqual(initialFilter);
      expect(routerEl.push).not.toHaveBeenCalled();

      const settingsItem = Array.from(
        el.renderRoot.querySelectorAll<HTMLIonItemElement>('#search-menu-popover ion-item')
      ).find((item) => item.textContent?.includes('Search Settings'));
      expect(settingsItem).toBeDefined();
      settingsItem?.click();
      expect(routerEl.push).not.toHaveBeenCalled();

      const searchMenuButton = el.renderRoot
        .querySelector<HTMLIonButtonElement>('ion-button app-icon[name="manage_search"]')
        ?.closest('ion-button');
      expect(searchMenuButton).not.toBeNull();
      searchMenuButton?.dispatchEvent(new CustomEvent('click', { bubbles: true }));
      expect(routerEl.push).not.toHaveBeenCalled();
    });

    it('updates query, sorts by relevance on first search, and redirects to /recipes on Enter key press', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      expect(el.searchCtx.filter.sortBy).toBe(SortBy.Name);
      expect(el.searchCtx.filter.sortDir).toBe(SortDir.Asc);

      const searchbar = el.renderRoot.querySelector<HTMLIonSearchbarElement>('ion-searchbar');
      expect(searchbar).not.toBeNull();
      if (searchbar) {
        searchbar.value = 'pasta';
        searchbar.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      }

      expect(el.searchCtx.filter.query).toBe('pasta');
      expect(el.searchCtx.filter.sortBy).toBe(SortBy.Relevance);
      expect(el.searchCtx.filter.sortDir).toBe(SortDir.Desc);
      expect(routerEl.push).toHaveBeenCalledWith('/recipes');
    });

    it('preserves existing sort settings on Enter key press when search is already customized', async () => {
      setSearchFilter({
        ...getDefaultSearchFilter(),
        tags: ['dinner'],
        sortBy: SortBy.Rating,
        sortDir: SortDir.Asc,
      });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const searchbar = el.renderRoot.querySelector<HTMLIonSearchbarElement>('ion-searchbar');
      expect(searchbar).not.toBeNull();
      if (searchbar) {
        searchbar.value = 'pasta';
        searchbar.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      }

      expect(el.searchCtx.filter.query).toBe('pasta');
      expect(el.searchCtx.filter.sortBy).toBe(SortBy.Rating);
      expect(el.searchCtx.filter.sortDir).toBe(SortDir.Asc);
      expect(routerEl.push).toHaveBeenCalledWith('/recipes');
    });

    it('preserves default sort settings on Enter key press when query is empty', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const searchbar = el.renderRoot.querySelector<HTMLIonSearchbarElement>('ion-searchbar');
      expect(searchbar).not.toBeNull();
      if (searchbar) {
        searchbar.value = '';
        searchbar.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      }

      expect(el.searchCtx.filter.query).toBe('');
      expect(el.searchCtx.filter.sortBy).toBe(SortBy.Name);
      expect(el.searchCtx.filter.sortDir).toBe(SortDir.Asc);
      expect(routerEl.push).toHaveBeenCalledWith('/recipes');
    });

    it('clears query and redirects to /recipes on ionClear event', async () => {
      setSearchFilter({
        ...getDefaultSearchFilter(),
        query: 'pasta',
      });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const searchbar = el.renderRoot.querySelector<HTMLIonSearchbarElement>('ion-searchbar');
      expect(searchbar).not.toBeNull();
      searchbar?.dispatchEvent(new CustomEvent('ionClear', { bubbles: true }));

      expect(el.searchCtx.filter.query).toBe('');
      expect(routerEl.push).toHaveBeenCalledWith('/recipes');
    });

    it('resets to default search filter and redirects to /recipes on reset button click', async () => {
      setSearchFilter({
        ...getDefaultSearchFilter(),
        query: 'pasta',
        tags: ['dinner'],
      });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const resetItem = Array.from(
        el.renderRoot.querySelectorAll<HTMLIonItemElement>('#search-menu-popover ion-item')
      ).find((item) => item.textContent?.includes('Reset Search'));
      expect(resetItem).toBeDefined();
      resetItem?.click();

      expect(el.searchCtx.filter).toEqual(getDefaultSearchFilter());
      expect(routerEl.push).toHaveBeenCalledWith('/recipes');
    });

    it('presents search menu popover when search menu button is clicked', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      const popover = el.renderRoot.querySelector<HTMLIonPopoverElement>('#search-menu-popover');
      expect(popover).not.toBeNull();
      if (popover) {
        popover.present = vi.fn().mockResolvedValue(undefined);
      }

      const searchMenuButton = el.renderRoot
        .querySelector<HTMLIonButtonElement>('ion-button app-icon[name="manage_search"]')
        ?.closest('ion-button');
      expect(searchMenuButton).not.toBeNull();
      searchMenuButton?.click();

      expect(popover?.present).toHaveBeenCalled();
    });
  });

  describe('search scroll position', () => {
    beforeEach(() => {
      setCurrentUser({ id: 1, username: 'testuser', accessLevel: AccessLevel.Viewer });

      fetchMocker.mockResponse((req: Request) => {
        if (req.url.match(/\/app\/info$/)) {
          return { status: 200, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(mockInfo) };
        }
        if (req.url.match(/\/app\/configuration$/)) {
          return { status: 200, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(mockConfig) };
        }
        if (req.url.includes('/recipes')) {
          return {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ total: 100, recipes: [] }),
          };
        }
        if (req.url.includes('/tags')) {
          return {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ total: 0, tags: [] }),
          };
        }
        return { status: 404 };
      });
    });

    it.each([
      {
        description: 'changing page forward',
        initialPage: 1,
        action: (el: AppRoot) => el.searchCtx.setPage(2),
        expectedPage: 2,
      },
      {
        description: 'changing page backward',
        initialPage: 2,
        action: (el: AppRoot) => el.searchCtx.setPage(1),
        expectedPage: 1,
      },
      {
        description: 'changing search filter',
        initialPage: 2,
        action: (el: AppRoot) => el.searchCtx.setFilter({ ...el.searchCtx.filter, query: 'soup' }),
        expectedPage: 1,
      },
      {
        description: 'changing search settings',
        initialPage: 2,
        action: (el: AppRoot) => el.searchCtx.setSettings({ ...el.searchCtx.settings, viewMode: SearchViewMode.List }),
        expectedPage: 1,
      },
      {
        description: 'changing results per page',
        initialPage: 2,
        action: (el: AppRoot) => el.searchCtx.setResultsPerPage(60),
        expectedPage: 1,
      },
    ])('resets scrollPosition to 0 when $description', async ({ initialPage, action, expectedPage }) => {
      sessionStorage.setItem('searchPage', JSON.stringify(initialPage));
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;

      el.searchCtx.setScrollPosition(450);
      await el.updateComplete;
      expect(el.searchCtx.scrollPosition).toBe(450);

      action(el);
      await new Promise((resolve) => setTimeout(resolve, 20));
      await el.updateComplete;

      expect(el.searchCtx.scrollPosition).toBe(0);
      expect(el.searchCtx.page).toBe(expectedPage);
    });
  });

  describe('window popstate event', () => {
    it('handles window popstate without error', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      expect(el).toBeDefined();

      expect(() => {
        window.dispatchEvent(new PopStateEvent('popstate'));
      }).not.toThrow();
    });
  });

  describe('pageTitle state and active navigation highlighting', () => {
    function setupRouterOutlet(root: ReactiveElement) {
      const routerOutlet = root.renderRoot.querySelector<HTMLIonRouterOutletElement>('ion-router-outlet');
      if (routerOutlet) {
        routerOutlet.getRouteId = vi.fn().mockResolvedValue(undefined);
      }
      return root.querySelector('ion-router');
    }

    beforeEach(() => {
      setCurrentUser({ id: 1, username: 'testuser', accessLevel: AccessLevel.Viewer });
    });

    it('has empty pageTitle initially and clears pageTitle on unmatched routes like /login', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;
      const router = setupRouterOutlet(el);
      expect(router).not.toBeNull();

      // Initially pageTitle is empty: no ion-text in ion-title
      const title = el.renderRoot.querySelector('ion-title');
      expect(title?.querySelector('ion-text')).toBeNull();

      // Navigate to /recipes first to set a non-empty pageTitle
      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: '/recipes', from: '/' } }));
      await el.updateComplete;
      expect(title?.querySelector('ion-text')?.textContent?.trim()).toBe('| Recipes');

      // Navigate to unmatched route /login -> clears pageTitle
      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: '/login', from: '/recipes' } }));
      await el.updateComplete;

      expect(title?.querySelector('ion-text')).toBeNull();

      const toolbarButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button');
      toolbarButtons.forEach((btn) => {
        expect(btn.getAttribute('fill')).toBe('clear');
        expect(btn.classList).not.toContain('active');
      });

      const menuItems = el.renderRoot.querySelectorAll('ion-menu ion-item[href]');
      menuItems.forEach((item) => {
        expect(item.getAttribute('color')).toBeNull();
        expect(item.hasAttribute('detail')).toBe(false);
        expect(item.classList).not.toContain('active');
      });
    });

    it('updates pageTitle to "Home" on root route "/" and highlights only the Home side menu item', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;
      const router = setupRouterOutlet(el);

      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: '/', from: '' } }));
      await el.updateComplete;

      const titleText = el.renderRoot.querySelector('ion-title ion-text');
      expect(titleText).not.toBeNull();
      expect(titleText?.textContent?.trim()).toBe('| Home');

      // Home is not in toolbar, so all toolbar buttons remain inactive
      const toolbarButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button');
      expect(toolbarButtons.length).toBeGreaterThan(0);
      toolbarButtons.forEach((btn) => {
        expect(btn.getAttribute('fill')).toBe('clear');
        expect(btn.classList).not.toContain('active');
      });

      const homeItem = el.renderRoot.querySelector('ion-menu ion-item[href="/"]');
      expect(homeItem?.getAttribute('color')).toBe('secondary');
      expect(homeItem?.hasAttribute('detail')).toBe(true);
      expect(homeItem?.classList).toContain('active');

      const recipesItem = el.renderRoot.querySelector('ion-menu ion-item[href="/recipes"]');
      expect(recipesItem?.getAttribute('color')).toBeNull();
      expect(recipesItem?.hasAttribute('detail')).toBe(false);
      expect(recipesItem?.classList).not.toContain('active');
    });

    it.each([
      { route: '/recipes', description: 'exact route "/recipes"' },
      { route: '/recipes/123', description: 'dynamic route "/recipes/123"' },
      { route: '/recipes/456/', description: 'dynamic route with trailing slash "/recipes/456/"' },
    ])('updates pageTitle to "Recipes" and highlights matching buttons for $description', async ({ route }) => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;
      const router = setupRouterOutlet(el);

      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: route, from: '/' } }));
      await el.updateComplete;

      const titleText = el.renderRoot.querySelector('ion-title ion-text');
      expect(titleText).not.toBeNull();
      expect(titleText?.textContent?.trim()).toBe('| Recipes');

      // Toolbar: both desktop and mobile Recipes buttons are active/solid; others are clear
      const recipesButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button[href="/recipes"]');
      expect(recipesButtons).toHaveLength(2);
      recipesButtons.forEach((btn) => {
        expect(btn.getAttribute('fill')).toBe('solid');
        expect(btn.classList).toContain('active');
      });

      const otherButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button:not([href="/recipes"])');
      expect(otherButtons.length).toBeGreaterThan(0);
      otherButtons.forEach((btn) => {
        expect(btn.getAttribute('fill')).toBe('clear');
        expect(btn.classList).not.toContain('active');
      });

      // Side menu: Recipes is active, Home is inactive
      const recipesItem = el.renderRoot.querySelector('ion-menu ion-item[href="/recipes"]');
      expect(recipesItem?.getAttribute('color')).toBe('secondary');
      expect(recipesItem?.hasAttribute('detail')).toBe(true);
      expect(recipesItem?.classList).toContain('active');

      const homeItem = el.renderRoot.querySelector('ion-menu ion-item[href="/"]');
      expect(homeItem?.getAttribute('color')).toBeNull();
      expect(homeItem?.hasAttribute('detail')).toBe(false);
      expect(homeItem?.classList).not.toContain('active');
    });

    it('matches parent and child link on child routes like "/settings/preferences"', async () => {
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;
      const router = setupRouterOutlet(el);

      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: '/settings/preferences', from: '/' } }));
      await el.updateComplete;

      const titleText = el.renderRoot.querySelector('ion-title ion-text');
      expect(titleText).not.toBeNull();
      expect(titleText?.textContent?.trim()).toBe('| Settings');

      // Toolbar: Settings buttons are active/solid
      const settingsButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button[href="/settings"]');
      expect(settingsButtons).toHaveLength(2);
      settingsButtons.forEach((btn) => {
        expect(btn.getAttribute('fill')).toBe('solid');
        expect(btn.classList).toContain('active');
      });

      // Side menu: parent Settings item has active class and secondary icon/label, while child Preferences item has secondary color and detail
      const settingsItem = el.renderRoot.querySelector('ion-menu ion-item[href="/settings"]');
      expect(settingsItem?.getAttribute('color')).toBeNull();
      expect(settingsItem?.hasAttribute('detail')).toBe(false);
      expect(settingsItem?.classList).toContain('active');
      expect(settingsItem?.querySelector('[slot="start"]')?.getAttribute('color')).toBe('secondary');
      expect(settingsItem?.querySelector('ion-label')?.getAttribute('color')).toBe('secondary');

      const preferencesItem = el.renderRoot.querySelector('ion-menu ion-item[href="/settings/preferences"]');
      expect(preferencesItem?.getAttribute('color')).toBe('secondary');
      expect(preferencesItem?.hasAttribute('detail')).toBe(true);
      expect(preferencesItem?.classList).toContain('active');

      const searchesItem = el.renderRoot.querySelector('ion-menu ion-item[href="/settings/searches"]');
      expect(searchesItem?.getAttribute('color')).toBeNull();
      expect(searchesItem?.hasAttribute('detail')).toBe(false);
      expect(searchesItem?.classList).not.toContain('active');
    });

    it('clears pageTitle on unmatched routes like /login when user is unauthenticated', async () => {
      setCurrentUser(undefined);
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;
      const router = setupRouterOutlet(el);

      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: '/login', from: '' } }));
      await el.updateComplete;

      const title = el.renderRoot.querySelector('ion-title');
      expect(title?.querySelector('ion-text')).toBeNull();

      const toolbarButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button');
      expect(toolbarButtons).toHaveLength(0);

      const menuItems = el.renderRoot.querySelectorAll('ion-menu ion-item[href]');
      menuItems.forEach((item) => {
        expect(item.classList).not.toContain('active');
      });
    });

    it('updates pageTitle to "Home" on root route "/" and highlights Home without toolbar buttons when user is unauthenticated', async () => {
      setCurrentUser(undefined);
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);
      await el.updateComplete;
      const router = setupRouterOutlet(el);

      router?.dispatchEvent(new CustomEvent('ionRouteDidChange', { detail: { to: '/', from: '' } }));
      await el.updateComplete;

      const titleText = el.renderRoot.querySelector('ion-title ion-text');
      expect(titleText).not.toBeNull();
      expect(titleText?.textContent?.trim()).toBe('| Home');

      const toolbarButtons = el.renderRoot.querySelectorAll('#toolbar-menu ion-button');
      expect(toolbarButtons).toHaveLength(0);

      const homeItem = el.renderRoot.querySelector('ion-menu ion-item[href="/"]');
      expect(homeItem).not.toBeNull();
      expect(homeItem?.getAttribute('color')).toBe('secondary');
      expect(homeItem?.hasAttribute('detail')).toBe(true);
      expect(homeItem?.classList).toContain('active');
    });
  });

  describe('logout and auth expiration', () => {
    it('clears state when user logs out', async () => {
      setCurrentUser({
        id: 1,
        username: 'viewer',
        accessLevel: AccessLevel.Viewer,
      });
      const el = await fixture<AppRoot>(html`<app-root></app-root>`);

      const logoutItem = Array.from(el.renderRoot.querySelectorAll('ion-item')).find((item) =>
        item.textContent?.includes('Logout')
      );
      expect(logoutItem).toBeDefined();

      logoutItem?.click();
      await new Promise((resolve) => setTimeout(resolve, 50));

      expect(el.userCtx.user).toBeUndefined();
    });
  });

  describe('registered page components', () => {
    it('defines and registers all page components', () => {
      expect(customElements.get('page-home')).toBeDefined();
      expect(customElements.get('page-login')).toBeDefined();
      expect(customElements.get('page-search')).toBeDefined();
      expect(customElements.get('page-recipe')).toBeDefined();
      expect(customElements.get('page-tags')).toBeDefined();
      expect(customElements.get('page-settings')).toBeDefined();
      expect(customElements.get('page-admin')).toBeDefined();
      expect(customElements.get('page-settings-preferences')).toBeDefined();
      expect(customElements.get('page-settings-searches')).toBeDefined();
      expect(customElements.get('page-settings-security')).toBeDefined();
      expect(customElements.get('page-admin-configuration')).toBeDefined();
      expect(customElements.get('page-admin-users')).toBeDefined();
      expect(customElements.get('page-admin-maintenance')).toBeDefined();
    });
  });
});
