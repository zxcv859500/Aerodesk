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

export function summarizeTelemetry(events) {
  const values = events.filter((event) => Number.isFinite(event.valueMs)).map((event) => event.valueMs);
  if (!values.length) return { samples: 0, medianMs: null, p95Ms: null };
  values.sort((a, b) => a - b);
  const percentile = (ratio) => values[Math.min(values.length - 1, Math.floor((values.length - 1) * ratio))];
  return { samples: values.length, medianMs: percentile(0.5), p95Ms: percentile(0.95) };
}
