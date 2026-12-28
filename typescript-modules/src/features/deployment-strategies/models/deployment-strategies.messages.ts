/** Message keys for failed rollout requests; server detail is never rendered (UI-05). */
export const ROLLOUT_ERROR_MESSAGES = {
  "rollout.invalid": "The request is not valid. Check the fields and try again.",
  "rollout.signedOut": "Your session has ended. Sign in again.",
  "rollout.forbidden": "You do not have permission for this action.",
  "rollout.notFound": "The application, rollout, cluster or namespace was not found.",
  "rollout.conflict": "The rollout is not in a state that allows this action.",
  "rollout.stale": "The rollout changed since it was loaded. Reload and try again.",
  "rollout.ruleRefused": "A rollout rule refused the request. Check the destination rule subsets and pods.",
  "rollout.throttled": "Too many requests. Try again shortly.",
  "rollout.unavailable": "A service the rollout depends on is unavailable.",
  "rollout.failed": "The request failed."
} as const;

const KEY_BY_STATUS: Record<number, keyof typeof ROLLOUT_ERROR_MESSAGES> = {
  400: "rollout.invalid", 401: "rollout.signedOut", 403: "rollout.forbidden", 404: "rollout.notFound",
  409: "rollout.conflict", 412: "rollout.stale", 422: "rollout.ruleRefused", 428: "rollout.stale",
  429: "rollout.throttled", 502: "rollout.unavailable", 503: "rollout.unavailable", 504: "rollout.unavailable"
};

export function rolloutErrorMessage(status: number, traceId?: string): string {
  const message = ROLLOUT_ERROR_MESSAGES[KEY_BY_STATUS[status] ?? "rollout.failed"];
  return traceId ? `${message} (trace ${traceId})` : message;
}
