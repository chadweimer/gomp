---
name: writing-tests
description: Guide for writing tests in GOMP. Use this when asked to create or run tests.
---

# Writing Tests in GOMP

**ALWAYS use this skill when asked to write or add tests.**

## Backend Go Server

Use this guide for consistent tests across API, DB, and middleware layers.

### Core Patterns

- **Always favor table-driven tests** across all Go test suites (`api/`, `db/`, etc.), defining slice-of-struct cases run in subtests via `t.Run(test.name, ...)`.
- Keep tests in package-local `*_test.go` files near the implementation.
- Focus on behavior and contract verification over implementation detail.

### API Layer Tests (`api/`)

- Test the strict handler methods on `apiHandler` directly using table-driven tests and `gomock` (`t.Context()`, `GetXRequestObject`, and asserting on `GetXResponseObject` union types).
- Use `httptest.NewRequest` and `httptest.NewRecorder` when testing middleware, authentication wrappers, or raw routing layers.
- Verify:
  - Return types and payload matching (e.g. `GetNotes200JSONResponse`, `GetNotes404Response`)
  - Error mapping and consistency
  - Auth/permission behavior

### DB Layer Tests (`db/`)

- Use table-driven tests with `go-sqlmock` for SQL expectation tests.
- Assert SQL statements, bind argument ordering, and scan behavior.
- Include not-found and error-path checks.

### Mocks and Interfaces

- Use generated mocks under:
  - `mocks/db/mocks.gen.go`
  - `mocks/fileaccess/mocks.gen.go`
- Regenerate with `task codegen` or `go generate ./...` when interfaces change.

## Frontend Tests (Lit + Vitest)

Use this guide for component tests under `static/src/components/**/*.spec.ts`.

### Core Setup & Lifecycle

- Mount components with `fixture<ComponentName>(html`<component-tag ...></component-tag>`)` from `@open-wc/testing`.
- Always `await el.updateComplete` (or re-query DOM) after interactions, clicks, or property updates to let Lit finish its reactive update cycle.
- In `beforeEach` and `afterEach`:
  - `clearTestStorage()` from `testing/context-helpers` (or `localStorage?.clear();` and `sessionStorage?.clear();`) to avoid leaking storage state.
  - `fetchMocker.resetMocks()` to clear mock routes and recorded calls.
  - Mock contexts using helpers from `testing/context-helpers` (`createMockUserContext`, `createMockSearchContext`, etc.).
  - Restore `globalThis.fetch` and call `vi.restoreAllMocks()`.
  - Clean up any manually mounted DOM elements (e.g., mock router) in `afterEach`.
- Always use specific matchers (e.g., `toHaveLength`, `toBeNull`, `toBeDefined`, `toContain`, etc) instead of generic assertions like `expect(x).toBe(y)`.

### Parameterized Tests (`it.each`)

- **Avoid duplicate test cases**: When testing multiple similar inputs, event types, or branches with identical test setup and assertion logic (e.g., `'touchend'`, `'touchcancel'`, `'touchmove'`), always parameterize the test with `it.each` rather than writing duplicate `it(...)` blocks. SonarQube flags repetitive test blocks that only differ by parameters/events and requires them to be parameterized:

  ```ts
  it.each(['touchend', 'touchcancel', 'touchmove'])(
    'cancels long-press when %s occurs before 500ms',
    async (eventName) => {
      // test logic using eventName
    }
  );
  ```

  For multi-parameter cases, pass arrays of objects or tuples:

  ```ts
  it.each([
    { input: 'val1', expected: true },
    { input: 'val2', expected: false },
  ])('evaluates $input to $expected', async ({ input, expected }) => {
    // test logic
  });
  ```

### Mocking HTTP Requests (`fetchMocker`)

- Import `fetchMocker` from relative path to `vitest.setup.ts`.
- Mock responses matching `req.url` (regex) and `req.method`:

  ```ts
  fetchMocker.mockResponse((req: Request) => {
    if (req.url.match(/\/recipes\/\d+$/) && req.method === 'GET') {
      return { status: 200, body: JSON.stringify(mockRecipe) };
    }
    return { status: 404, body: '' };
  });
  ```

- Inspect outgoing payloads:

  ```ts
  const putReq = requests.find(r => r.url.match(/\/recipes\/1$/) && r.method === 'PUT');
  const body = (await putReq?.clone().json()) as Recipe;
  expect(body.name).toBe('Updated Recipe');
  ```

### Mocking Ionic Controllers & Overlays

- Controllers (`alertController`, `modalController`, `actionSheetController`, `toastController`, `loadingController`) from `@ionic/core` are singletons.
- Provide typed mock helpers to avoid `any` and satisfy linter:

  ```ts
  function mockModal(data: unknown = null): HTMLIonModalElement {
    return {
      present: vi.fn().mockResolvedValue(undefined),
      onDidDismiss: vi.fn().mockResolvedValue({ data }),
    } as unknown as HTMLIonModalElement;
  }

  function mockAlert(role = 'confirm'): HTMLIonAlertElement {
    return {
      present: vi.fn().mockResolvedValue(undefined),
      onDidDismiss: vi.fn().mockResolvedValue({ role }),
    } as unknown as HTMLIonAlertElement;
  }

  function mockToast(): HTMLIonToastElement {
    return {
      present: vi.fn().mockResolvedValue(undefined),
    } as unknown as HTMLIonToastElement;
  }
  ```

- **Avoid `@typescript-eslint/unbound-method` errors**: Store the spy in a variable and assert against it rather than passing `controller.create` directly into `expect()`:

  ```ts
  const createAlertSpy = vi.spyOn(alertController, 'create').mockResolvedValue(mockAlert('confirm'));
  // ... trigger action ...
  expect(createAlertSpy).toHaveBeenCalledWith(expect.objectContaining({ header: 'Delete Recipe?' }));
  ```

### Mocking Navigation (`ion-router`)

- When components call `redirect(route)` (which queries `document.querySelector('ion-router')`), attach a mock router to `document.body` in `beforeEach`:

  ```ts
  let routerEl: HTMLIonRouterElement;
  beforeEach(() => {
    routerEl = document.createElement('ion-router');
    routerEl.push = vi.fn().mockResolvedValue(true);
    document.body.appendChild(routerEl);
  });
  afterEach(() => {
    routerEl.remove();
  });
  ```

- Assert navigation with `expect(routerEl.push).toHaveBeenCalledWith('/recipes');`.

### Role-Based Access Control (RBAC) Testing

- Modify `state.currentUser` directly with desired `AccessLevel`:
  - `AccessLevel.Viewer` (or `undefined`): verify `readonly={true}` on child components, editor actions hidden from menus/toolbars.
  - `AccessLevel.Editor` / `AccessLevel.Admin`: verify full action controls visible and functional.

### Child Component Events & Queries

- Query components using their custom element tag names and cast or type with their exported class: `el.renderRoot.querySelector<RecipeViewer>('recipe-viewer')`.
- Trigger component custom events via `dispatchEvent`:

  ```ts
  recipeViewer?.dispatchEvent(new CustomEvent('ratingSelected', { detail: 5 }));
  await el.updateComplete;
  ```

### Linting Guardrails

- Avoid `as any` or `@typescript-eslint/no-unsafe-*` violations.
- Avoid passing unbound object methods into `expect()`.
- Cast overlay messages when asserting strings: `expect(alertOptions.message as string).toContain('...');` to satisfy `@typescript-eslint/no-base-to-string`.
- Parameterize repetitive tests with `it.each` to satisfy SonarQube's rule against duplicate test cases.

## For All Types

### Coverage Expectations

- Add tests for success path and at least one meaningful failure path.
- For write endpoints, verify side effects and returned payload shape.
- For auth-sensitive endpoints, test denied and allowed roles.

### Validation Loop

1. `task codegen` (if schemas/interfaces changed)
2. `task test`
3. `task lint`

### Guardrails

- Do not test generated files directly.
- Avoid brittle tests that depend on exact log text or unrelated ordering.
- Keep fixtures minimal and focused.
