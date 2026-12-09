# Frontend guide

Svelte 5 (runes), TypeScript, Vite, plain CSS. Tests run on Node's own test runner.

```
src/
  App.svelte            composition root only
  dev/                  dev-only A2UI gallery at /a2ui (main.ts loads it when import.meta.env.DEV); never imported by the app
  components/
    atoms/              single elements: Icon, Dropdown, Wordmark, Avatar, ThinkingDots
    molecules/          small groups: ChatMessage, HistoryList, FileCard, Welcome...
    a2ui/               thin renderers for the allowed A2UI catalog components
    organisms/          sections: Sidebar, ChatFeed, Composer, LookupCard, A2UI...
    templates/          page layout: ChatTemplate
  lib/
    api/                one file per resource; client.ts is the only fetch wrapper
    a2ui/               A2UI v1.0: parser.ts (fail-closed policy), runtime.ts (@a2ui/web_core, loaded on demand), fixtures/
    chat/               session (coordinator), conversations, lookup, services, documents
    content/            Markdown and trusted resource links
    i18n/               English keys; si.ts and ta.ts load on demand
    preferences/        theme and language
    verification/       hCaptcha loader, pointer mapping
    webmcp/             browser tools for AI agents
  styles/               index.css imports in cascade order
```

## Rules

- A component imports only from its own level or lower. `lib/` never imports components.
- Put state and requests in `lib/chat/*.svelte.ts`; components render and forward events.
- `ChatSession` drops late replies by comparing its epoch. Keep that check after every `await`.
- Files that Node tests import use explicit `.ts` extensions and no runes or Svelte imports.
- Show user text through `t()`. Add new keys to both `si.ts` and `ta.ts`; a test checks that they match.
- `{@html}` is allowed only for the Markdown renderer and constant icons.
- Add new icons to `atoms/Icon.svelte`.
- Use color tokens from `styles/tokens.css`; support light and dark themes.
- Later style files intentionally override earlier ones. Do not reorder `styles/index.css`.
- Every control needs an accessible name, visible focus and keyboard operation. Respect reduced motion.
- Keep the first load small: size images for their slot and keep large dependencies behind `import()`. Do not defer tiny visible components; late mounting breaks scrolling and closes open menus.

## Known gaps

- `DoenetsCard`, `FileCard` and `NativeCaptcha` text, and some error messages, are English only. Have a fluent speaker provide the Sinhala and Tamil.
- `density.css`, `rail.css` and `sidebar-toggle.css` override earlier rules; merge them only with screenshot comparison.
- There is no committed browser test suite.
