import { type Result, ok } from "./client-kernel/index";

// List reads follow meta.page.nextCursor until the last page (API contract Part V.1).
// shortcut: every page is loaded into memory, use server-side search and Load more when a list gets slow to open.
type Envelope = { data?: any; meta?: { page?: { nextCursor?: string; hasMore?: boolean } } } | null;

const nextCursor = (body: Envelope) => (body?.meta?.page?.hasMore === false ? "" : body?.meta?.page?.nextCursor ?? "");

function withCursor(url: string, cursor: string): string {
  const [path, query = ""] = url.split("?");
  const params = new URLSearchParams(query);
  params.set("cursor", cursor);
  return `${path}?${params}`;
}

/** One page only, for streams such as logs where walking every cursor never ends. */
export async function fetchFirstPage(url: string, init?: RequestInit): Promise<{ response: Response; body: any }> {
  const response = await fetch(url, init);
  return { response, body: await response.json().catch(() => null) };
}

/** `fetch` plus JSON body, with the rows of every page merged into `data`. A failed page is returned as the result, so a partial list never looks complete. */
export async function fetchAllPages(url: string, init?: RequestInit, fetcher: typeof fetch = fetch): Promise<{ response: Response; body: any }> {
  let response = await fetcher(url, init);
  let body = await response.json().catch(() => null);
  const seen = new Set<string>();
  let cursor = (init?.method ?? "GET") === "GET" && response.ok ? nextCursor(body) : "";
  while (cursor && !seen.has(cursor)) {
    seen.add(cursor);
    response = await fetcher(withCursor(url, cursor), init);
    const next = await response.json().catch(() => null);
    if (!response.ok || !next) return { response, body: next };
    const key = Array.isArray(body.data?.items) ? "items" : "regions";
    const data = Array.isArray(body.data) ? body.data.concat(next.data) : { ...next.data, [key]: body.data[key].concat(next.data[key]) };
    body = { ...next, data };
    cursor = nextCursor(next);
  }
  return { response, body };
}

/** The same walk for adapter methods that already return one `{ items, nextCursor }` page. */
export async function allPages<T, E>(
  fetchPage: (cursor: string) => Promise<Result<{ readonly items: readonly T[]; readonly nextCursor?: string; readonly hasMore?: boolean }, E>>
): Promise<Result<{ items: T[]; nextCursor: string; hasMore: boolean }, E>> {
  const items: T[] = [];
  const seen = new Set<string>();
  let cursor = "";
  do {
    seen.add(cursor);
    const res = await fetchPage(cursor);
    if (!res.success) return res;
    items.push(...res.data.items);
    cursor = res.data.hasMore === false ? "" : res.data.nextCursor ?? "";
  } while (cursor && !seen.has(cursor));
  return ok({ items, nextCursor: "", hasMore: false });
}
