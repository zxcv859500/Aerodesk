export const MAX_RECOVERY_ATTEMPTS = 3;

export function recoveryDecision(attempts) {
  if (!Number.isInteger(attempts) || attempts < 0 || attempts >= MAX_RECOVERY_ATTEMPTS)
    return { retry: false, delayMs: 0 };
  return { retry: true, delayMs: Math.min(1000 * 2 ** attempts, 8000) };
}

export function shouldRetryRelayError(message, recoveryAttempts) {
  return (
    recoveryDecision(recoveryAttempts).retry &&
    recoveryAttempts > 0 &&
    (message === 'authentication failed' || message === 'session unavailable')
  );
}
