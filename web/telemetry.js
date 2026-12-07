const MAX_EVENTS = 10_000;

// Viewer performance time is only comparable within this browser. Host event
// times stay separate; subtracting clocks from different machines is invalid.
export function createTelemetry(clock = () => performance.now()) {
  let sequence = 0;
  const events = [];
  const record = (type, data = {}) => {
    const event = { sequence: ++sequence, type, atMs: clock(), ...data };
    events.push(event);
    if (events.length > MAX_EVENTS) events.shift();
    return event;
  };
  return {
    record,
    snapshot() {
      return { schema: 1, clock: "viewer-performance-now", events: events.slice() };
    },
  };
}

export function addTelemetryId(event, id) {
  if (!event || !Number.isSafeInteger(id) || id < 1) return event;
  return { ...event, telemetryId: id };
}

export function setBoundedMapEntry(map, key, value, maxEntries) {
  if (!(map instanceof Map) || !Number.isSafeInteger(maxEntries) || maxEntries < 1)
    throw new RangeError('A map and a positive integer limit are required');
  if (!map.has(key) && map.size >= maxEntries)
    map.delete(map.keys().next().value);
  map.set(key, value);
}

export function summarizeTelemetry(events) {
  const values = events.filter((event) => Number.isFinite(event.valueMs)).map((event) => event.valueMs);
  if (!values.length) return { samples: 0, medianMs: null, p95Ms: null };
  values.sort((a, b) => a - b);
  const middle = Math.floor(values.length / 2);
  const medianMs = values.length % 2
    ? values[middle]
    : (values[middle - 1] + values[middle]) / 2;
  const p95Ms = values[Math.ceil(values.length * 0.95) - 1];
  return { samples: values.length, medianMs, p95Ms };
}
