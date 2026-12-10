export class APIError extends Error {
  status: number;
  constructor(message: string, status: number) { super(message); this.status = status; }
}

let sessionReady: Promise<unknown> | undefined;

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  if (path !== '/api/health') {
    sessionReady ??= api('/api/health').catch(error => { sessionReady = undefined; throw error; });
    await sessionReady;
  }
  const signal = options.signal ? AbortSignal.any([options.signal, AbortSignal.timeout(50_000)]) : AbortSignal.timeout(50_000);
  console.info(`api ${options.method ?? 'GET'} ${path}`);
  try {
    const response = await fetch(path, { ...options, signal });
    const text = response.status === 204 ? '' : await response.text();
    let data: any;
    try { data = text ? JSON.parse(text) : undefined; } catch { data = undefined; }
    if (!response.ok) throw new APIError(typeof data?.error === 'string' && data.error ? data.error : 'The service is temporarily unavailable. Please try again shortly.', response.status);
    if (text && data === undefined) throw new APIError('The service sent a reply that could not be read. Please try again.', response.status);
    return data;
  } catch (error) {
    console.error(`api ${options.method ?? 'GET'} ${path} failed`, error);
    if (error instanceof TypeError) throw new APIError('Could not reach the service. Check your connection and try again.', 0);
    throw error;
  }
}
