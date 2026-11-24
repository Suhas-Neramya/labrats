import MarkdownIt, { type Token } from 'markdown-it';

const markdown = new MarkdownIt({ html: false, breaks: true });
const MAX_URL_LENGTH = 2048;
const MAX_MARKDOWN_LENGTH = 30_000;
const MAX_FILES = 8;
const DOCUMENT_EXTENSIONS = new Set(['pdf', 'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx']);
const TRUSTED_HOSTS = new Set(['doenets.lk', 'www.doenets.lk']);

export type ResourceFile = { url: string; title: string; filename: string; extension: string };

function decodedPathSegments(pathname: string): string[] | undefined {
  try {
    const segments = pathname.split('/').map(segment => decodeURIComponent(segment));
    if (segments.some(segment => segment === '.' || segment === '..' || /[\\/\u0000-\u001f]/.test(segment))) return undefined;
    return segments;
  } catch {
    return undefined;
  }
}

export function getTrustedResourceFile(rawUrl: string, title?: string): ResourceFile | undefined {
  if (typeof rawUrl !== 'string' || rawUrl.length > MAX_URL_LENGTH || /[\\\u0000-\u0020]/.test(rawUrl)) return undefined;
  try {
    const authority = rawUrl.match(/^https:\/\/([^/?#]+)/i)?.[1];
    if (!authority || authority.includes(':')) return undefined;
    const url = new URL(rawUrl);
    if (url.protocol !== 'https:' || !TRUSTED_HOSTS.has(url.hostname.toLowerCase()) || url.username || url.password || url.port) return undefined;
    if (url.href.length > MAX_URL_LENGTH || url.pathname.includes('\\')) return undefined;
    const segments = decodedPathSegments(url.pathname);
    if (!segments || !url.pathname.startsWith('/images/resources/')) return undefined;
    const lastSegment = segments.at(-1) ?? '';
    const filename = lastSegment.trim();
    if (!filename || filename === '.' || filename === '..') return undefined;
    const match = filename.match(/\.([a-z0-9]{1,8})$/i);
    const extension = match?.[1].toLowerCase();
    if (!extension || !DOCUMENT_EXTENSIONS.has(extension)) return undefined;
    // Resource files are static; strip view parameters before using the bounded relay.
    url.search = ''; url.hash = '';
    const decodedTitle = typeof title === 'string' ? title.trim() : '';
    return { url: url.href, title: decodedTitle || filename, filename, extension };
  } catch {
    return undefined;
  }
}

export function resourceFileEndpoint(file: ResourceFile, download = false): string {
  const params = new URLSearchParams({ url: file.url });
  if (download) params.set('download', '1');
  return `/api/doenets/file?${params.toString()}`;
}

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
