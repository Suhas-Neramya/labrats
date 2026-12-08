type Parser = {
  renderMarkdown: typeof import('./markdown.ts').renderMarkdown;
  extractResourceFiles: typeof import('./extractResourceFiles.ts').extractResourceFiles;
};

/** Markdown parser in its own chunk. Synchronous once loaded, so answers do not reflow. */
class Renderer {
  parser = $state.raw<Parser>();
  #pending: Promise<void> | undefined;

  /** Never rejects: without the parser, answers stay readable as plain text. */
  load(): Promise<void> {
    this.#pending ??= Promise.all([import('./markdown.ts'), import('./extractResourceFiles.ts')])
      .then(([{ renderMarkdown }, { extractResourceFiles }]) => { this.parser = { renderMarkdown, extractResourceFiles }; })
      .catch(() => { this.#pending = undefined; });
    return this.#pending;
  }

  /** Warms the parser while idle so the first answer does not wait for it. */
  prefetch() {
    if ('requestIdleCallback' in window) requestIdleCallback(() => { void this.load(); }, { timeout: 4000 });
    else setTimeout(() => { void this.load(); }, 1500);
  }
}

export const renderer = new Renderer();
