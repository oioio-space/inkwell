/**
 * Sets `key` to `value` in `map` as its newest entry, after dropping the oldest entries so that at most `max` remain
 * (a `Map` iterates in insertion order, ECMA-262 §24.1). A key set again moves to the newest place: the map is a FIFO
 * for keys set once and a recency list for keys set again (FM1b-4f1, item M).
 */
export function remember<K, V>(map: Map<K, V>, key: K, value: V, max: number): void {
  map.delete(key);
  for (const oldest of map.keys()) {
    if (map.size < max) break;
    map.delete(oldest);
  }
  map.set(key, value);
}
