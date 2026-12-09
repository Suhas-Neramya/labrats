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
    const data = response.status === 204 ? undefined : await response.json();
    if (!response.ok) throw new APIError(data.error || 'The service is unavailable. Please try again.', response.status);
    return data;
  } catch (error) {
    console.error(`api ${options.method ?? 'GET'} ${path} failed`, error);
    throw error;
  }
}
