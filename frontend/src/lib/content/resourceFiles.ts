const MAX_URL_LENGTH = 2048;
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
