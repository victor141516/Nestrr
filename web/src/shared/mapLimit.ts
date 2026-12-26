/** Rejects like an aborted fetch; for steps between two requests. */
export function throwIfAborted(signal?: AbortSignal) {
  if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
}

/** Maps items in order with at most `limit` calls in flight. */
export async function mapLimit<T, R>(
  items: readonly T[],
  limit: number,
  map: (item: T) => Promise<R>,
  signal?: AbortSignal,
): Promise<R[]> {
  const results = new Array<R>(items.length);
  let next = 0;
  async function work() {
    while (next < items.length) {
      throwIfAborted(signal);
      const index = next++;
      results[index] = await map(items[index]!);
    }
  }
  await Promise.all(
    Array.from({ length: Math.min(limit, items.length) }, work),
  );
  throwIfAborted(signal);
  return results;
}
