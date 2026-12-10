// Everyday wording for what people read on screen.
const LABELS: Readonly<Record<string, string>> = {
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

export function problem(status: number): string {
  if (status === 400 || status === 422) return "Something in the form is not right. Check your answers and try again.";
  if (status === 401) return "You have been signed out. Sign in again.";
  if (status === 403) return "You do not have permission to do this. Ask your administrator.";
  if (status === 404) return "We could not find that. Check the ID you entered.";
  if (status === 409) return "This already exists, or someone else just changed it.";
  return "Something went wrong on our side. Please try again in a few minutes.";
}
