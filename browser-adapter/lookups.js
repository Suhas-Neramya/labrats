// The DoENETS /lookups wire the Go backend still calls, served by the general worker.
const STATUS = { running: 'loading', needs_input: 'awaiting_verification', done: 'complete', failed: 'failed' };

export function lookupsApi(worker) {
  const view = ({ id, status, message, result }) => ({ id, status: STATUS[status], message, ...(result ? { result } : {}) });
  return {
    start: async body => view(await worker.start({ site: 'doenets', input: body })),
    get: async id => view(await worker.get(id)),
    verification: id => worker.image(id),
    input: async (id, body) => view(await worker.answer(id, body)),
    remove: id => worker.remove(id),
  };
}
