/** GETs to the same URL with the same headers that are on the wire together share one request. Nothing is kept after it answers. */
export function shareInFlight(fetcher: typeof fetch): typeof fetch {
  const wire = new Map<string, Promise<Response>>();
  return (input, init) => {
    const method = init?.method ?? (input instanceof Request ? input.method : "GET");
    if (method.toUpperCase() !== "GET") {
      // A read sent before or during a write can answer with old data, so later reads must not join it.
      wire.clear();
      const done = () => wire.clear();
      const write = fetcher(input, init);
      write.then(done, done);
      return write;
    }
    // A caller that can abort keeps its own request, so one abort never cancels another caller.
    if (input instanceof Request || init?.signal) return fetcher(input, init);
    const key = JSON.stringify([String(input), init?.cache, init?.credentials, init?.redirect, [...new Headers(init?.headers)]]);
    let running = wire.get(key);
    if (!running) {
      const request = fetcher(input, init);
      const done = () => { if (wire.get(key) === request) wire.delete(key); };
      wire.set(key, request);
      request.then(done, done);
      running = request;
    }
    // Each caller reads its own copy of the body.
    return running.then((response) => response.clone());
  };
}
