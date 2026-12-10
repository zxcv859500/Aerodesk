const TURN_URL = /^turns?:/i;
const TURN_USERNAME = /^(\d{1,12}):([a-f0-9]{32})$/i;
const MAX_TIMER_DELAY = 2_147_483_647;

// coturn REST usernames begin with the credential expiry as Unix seconds.
// Refresh before the earliest TURN credential expires; STUN-only sessions do
// not need a planned reconnect.
export function turnCredentialRenewalDelay(iceServers, now = Date.now()) {
  if (!Array.isArray(iceServers) || !Number.isFinite(now)) return null;
  let earliestExpiry = Infinity;
  for (const server of iceServers) {
    if (!server || typeof server !== "object") continue;
    const urls = Array.isArray(server.urls) ? server.urls : [server.urls];
    if (!urls.some((url) => typeof url === "string" && TURN_URL.test(url)))
      continue;
    if (typeof server.username !== "string") continue;
    const match = TURN_USERNAME.exec(server.username);
    if (!match) continue;
    const expiry = Number(match[1]);
    if (Number.isSafeInteger(expiry) && expiry > 0)
      earliestExpiry = Math.min(earliestExpiry, expiry);
  }
  if (!Number.isFinite(earliestExpiry)) return null;

  const remaining = earliestExpiry * 1000 - now;
  if (remaining <= 0) return null;
  const lead = Math.min(5 * 60 * 1000, Math.max(1000, remaining * 0.1));
  return Math.min(MAX_TIMER_DELAY, Math.max(0, Math.floor(remaining - lead)));
}

export function usesRelayCandidatePair(report) {
  if (!report || typeof report.values !== "function") return false;
  const entries = Array.from(report.values());
  const candidates = new Map(
    entries
      .filter((stat) => stat.type === "local-candidate" || stat.type === "remote-candidate")
      .map((stat) => [stat.id, stat]),
  );
  const selectedPairIDs = new Set(
    entries
      .filter((stat) => stat.type === "transport")
      .map((stat) => stat.selectedCandidatePairId)
      .filter((id) => typeof id === "string"),
  );
  const selectedPairs = entries.filter(
    (stat) =>
      stat.type === "candidate-pair" &&
      (selectedPairIDs.size > 0
        ? selectedPairIDs.has(stat.id)
        : stat.selected === true ||
          (stat.selected === undefined && stat.nominated === true && stat.state === "succeeded")),
  );
  return selectedPairs.some((pair) =>
    [pair.localCandidateId, pair.remoteCandidateId].some(
      (id) => candidates.get(id)?.candidateType === "relay",
    ),
  );
}
