import MarkdownIt, { type Token } from 'markdown-it';
import { getTrustedResourceFile, type ResourceFile } from './resourceFiles.ts';

const markdown = new MarkdownIt({ html: false, breaks: true });
const MAX_MARKDOWN_LENGTH = 30_000;
const MAX_FILES = 8;

function plainLinkText(tokens: Token[]): string {
  return tokens.map(token => {
    if (token.type === 'text' || token.type === 'code_inline' || token.type === 'html_inline') return token.content;
    if (token.children) return plainLinkText(token.children);
    return '';
  }).join('').trim();
}

export function extractResourceFiles(content: string, limit = MAX_FILES): ResourceFile[] {
  if (typeof content !== 'string' || !content || limit <= 0) return [];
  const boundedLimit = Math.min(MAX_FILES, Math.floor(limit));
  const tokens = markdown.parse(content.slice(0, MAX_MARKDOWN_LENGTH), {});
  const seen = new Set<string>();
  const files: ResourceFile[] = [];

  function visit(tokenList: typeof tokens) {
    for (let index = 0; index < tokenList.length && files.length < boundedLimit; index++) {
      const token = tokenList[index];
      if (token.type === 'inline' && token.children) {
        for (let childIndex = 0; childIndex < token.children.length && files.length < boundedLimit; childIndex++) {
          const child = token.children[childIndex];
          if (child.type !== 'link_open') continue;
          let depth = 1;
          let closeIndex = childIndex + 1;
          for (; closeIndex < token.children.length; closeIndex++) {
            if (token.children[closeIndex].type === 'link_open') depth++;
            if (token.children[closeIndex].type === 'link_close' && --depth === 0) break;
          }
          const href = child.attrGet('href');
          if (href) {
            const file = getTrustedResourceFile(String(href), plainLinkText(token.children.slice(childIndex + 1, closeIndex)));
            if (file && !seen.has(file.url)) {
              seen.add(file.url);
              files.push(file);
            }
          }
          childIndex = closeIndex;
        }
      }
      if (token.children && token.type !== 'inline') visit(token.children);
    }
  }

  visit(tokens);
  return files;
}
