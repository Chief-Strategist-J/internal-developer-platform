// Turns a filled form into the request to send, and finds which actions a "How it works" step talks about.
export interface Field { name: string; type: string; required: boolean; options?: string[]; inPath?: boolean; pattern?: string; patternHint?: string; min?: number; max?: number; minLength?: number; requiredUnless?: string }
export interface Action {
  help?: string; feature: string; title: string; fields: Field[] }

export function buildRequest(path: string, fields: readonly Field[], values: Record<string, unknown>): { url: string; body: Record<string, unknown> } {
  let url = path;
  const body: Record<string, unknown> = {};
  for (const f of fields) {
    const raw = values[f.name];
    const value = typeof raw === "string" ? raw.trim() : raw;
    if (f.inPath) {
      url = url.replace(`{${f.name}}`, encodeURIComponent(String(value ?? "")));
    } else if (value === undefined || value === "" || (Array.isArray(value) && value.length === 0)) {
      if (f.type === "boolean") body[f.name] = false;
    } else {
      body[f.name] = f.type === "json" ? JSON.parse(String(value)) : value;
    }
  }
  return { url, body };
}
