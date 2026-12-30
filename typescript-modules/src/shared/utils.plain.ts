// Everyday wording for what people read on screen.
import MEANINGS from "./code-meanings.json";
const LABELS: Readonly<Record<string, string>> = {
  "budget usd": "Monthly budget", "estimated monthly usd": "Expected spend this month", "headroom usd": "Money left", "warn at usd": "Warn me at",
  "actual monthly usd": "Actual spend this month", warning: "Close to the budget?", "per cloud": "By cloud provider",
  "stack kind": "Type", "data bearing": "Holds data?", "spot tolerant": "Can use cheaper servers?",
  id: "ID", "subject id": "Person", "role name": "Role", "service name": "Application name", "service id": "Application",
  "app name": "Application name", "app ref": "Application", "type ref": "Environment type", "class ref": "Environment category",
  "image repository": "Where the new version is stored", "image digest": "Version fingerprint", image: "Version to run",
  "target image": "New version", "target revision": "Version", "duration seconds": "How long (seconds)", "duration mins": "How long (minutes)",
  "ttl seconds": "How long it lasts (seconds)", replicas: "Number of copies", justification: "Why do you need this?", reason: "Why do you need this?",
  "dry run": "Practice only, change nothing", prune: "Also delete things no longer needed", "env uid": "Environment ID", lifecycle: "Stage", owner: "Who looks after it"
};
const ACRONYMS = /\b(id|url|uri|mfa|cpu|dr|rto|rpo|tls|kms|api|jwks|oidc)\b/g;

export function label(name: string): string {
  const spaced = name.replace(/_/g, " ").replace(/([a-z0-9])([A-Z])/g, "$1 $2").toLowerCase();
  const text = LABELS[spaced] ?? spaced.replace(ACRONYMS, (w) => w.toUpperCase());
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** Server codes as normal text: ROLLED_BACK -> Rolled back, experimental -> Experimental. */
export function word(code: string): string {
  const known = (MEANINGS as Record<string, string>)[code];
  if (known) return known;
  const text = code.replace(/[_-]+/g, " ").toLowerCase().replace(ACRONYMS, (w) => w.toUpperCase());
  return text.charAt(0).toUpperCase() + text.slice(1);
}

// Only these columns hold codes; names and IDs must stay exactly as saved.
const CODE_COLUMNS = /(status|state|stage|lifecycle|tier|type|mode|phase|severity|strategy|environment|result|outcome|health|source|setting|kind)$/i;

export function show(value: string, column: string): string {
  // The server sends year 1 for a time that was never set.
  if (value.startsWith("0001-01-01T")) return "—";
  if (/^\d{4}-\d\d-\d\dT\d\d:\d\d/.test(value)) return new Date(value).toLocaleString();
  const isCode = /^[A-Z]+(_[A-Z]+)+$/.test(value) || (CODE_COLUMNS.test(column) && /^([A-Z]+|[a-z]+)([_-]([A-Z]+|[a-z]+))*$/.test(value));
  return isCode ? word(value) : value;
}

export function tone(code: string): "green" | "red" | "gray" {
  if (/fail|error|reject|block|critical|unhealthy|degraded|forbidden|violat/i.test(code)) return "red";
  return /^(active|succeeded|success|successful|passed|pass|healthy|ready|synced|approved|completed|published|resolved|merged|verified|rolled_back)$/i.test(code) ? "green" : "gray";
}

export function problem(status: number): string {
  if (status === 400 || status === 422) return "Something in the form is not right. Check your answers and try again.";
  if (status === 401) return "You have been signed out. Sign in again.";
  if (status === 403) return "You do not have permission to do this. Ask your administrator.";
  if (status === 404) return "We could not find that. Check the ID you entered.";
  if (status === 409) return "This already exists, or someone else just changed it.";
  return "Something went wrong on our side. Please try again in a few minutes.";
}
