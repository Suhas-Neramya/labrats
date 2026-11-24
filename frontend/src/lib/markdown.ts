import MarkdownIt from 'markdown-it';

// Disable raw HTML and remote images; the parser also rejects unsafe link protocols.
const markdown = new MarkdownIt({ html: false, breaks: true }).disable('image');

export function renderMarkdown(content: string): string {
  return markdown.render(content);
}
