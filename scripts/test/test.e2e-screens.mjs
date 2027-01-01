// Opens every screen and tab in a signed-in browser window and reports failed API requests and page errors.
// It only follows navigation and tabs: it never presses a button that saves, sends or deletes.
// Then checks docs/stacks-watch-observability-plan.html: screen against the real API and read-only SQL.
import { execFileSync } from 'node:child_process';
import { appendFileSync, readFileSync } from 'node:fs';

const { DATABASE_URL, PORTAL_URL, CDP_URL, SCREEN_SETTLE_MS, VIDEO_DIR } = process.env;
let frames;
if (!PORTAL_URL || !CDP_URL || !SCREEN_SETTLE_MS || !VIDEO_DIR) throw new Error('run it with: scripts/run/dev.sh e2e');

const pages = await fetch(`${CDP_URL}/json`).then((r) => r.json()).catch(() => []);
const page = pages.find((p) => p.type === 'page' && p.url.startsWith(PORTAL_URL));
if (!page) throw new Error(`no window on ${PORTAL_URL} with remote debugging at ${CDP_URL}`);

const ws = new WebSocket(page.webSocketDebuggerUrl);
await new Promise((done, fail) => { ws.addEventListener('open', done); ws.addEventListener('error', fail); });
let id = 0;
let here = 'start';
const waiting = new Map();
const problems = new Map();
const report = (text) => {
  if (!problems.has(text)) console.log(`FAIL ${text} (on ${here})`);
  problems.set(text, [...(problems.get(text) ?? []), here]);
};
ws.addEventListener('message', ({ data }) => {
  const { id: reply, result, method, params } = JSON.parse(data);
  if (reply) waiting.get(reply)?.(result);
  if (method === 'Network.responseReceived' && params.response.status >= 400 && params.response.url.includes('/api/')) {
    report(`${params.response.status} ${new URL(params.response.url).pathname}`);
  }
  if (method === 'Page.screencastFrame') {
    frames?.(params.data);
    send('Page.screencastFrameAck', { sessionId: params.sessionId });
  }
  if (method === 'Runtime.exceptionThrown') report(`page error: ${params.exceptionDetails.exception?.description?.split('\n')[0] ?? params.exceptionDetails.text}`);
});
const send = (method, params = {}) => new Promise((done) => { waiting.set(++id, done); ws.send(JSON.stringify({ id, method, params })); });
const run = async (expression) => (await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })).result.value;
const settle = () => new Promise((done) => setTimeout(done, Number(SCREEN_SETTLE_MS)));

const signedIn = () => run(`Number(JSON.parse(localStorage.getItem('idp-session') || 'null')?.until) > Date.now()`);
const tabs = () => run(`[...document.querySelectorAll('[role=tab]')].filter((t) => t.offsetParent && !t.disabled).map((t) => t.textContent.trim())`);
const openTab = (name) => run(`[...document.querySelectorAll('[role=tab]')].find((t) => t.offsetParent && t.textContent.trim() === ${JSON.stringify(name)})?.click()`);

// The browser records its own test window: a small second window (a hidden tab encodes nothing) paints the screencast frames and encodes them.
async function record(dir) {
  const path = `${dir}/idp-e2e-${new Date().toISOString().replace(/[:.]/g, '-')}.webm`;
  const { targetId } = await send('Target.createTarget', { url: 'about:blank', newWindow: true, width: 400, height: 300 });
  const target = (await fetch(`${CDP_URL}/json`).then((r) => r.json())).find((p) => p.id === targetId);
  const tab = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((done) => tab.addEventListener('open', done));
  const replies = new Map();
  let call = 0;
  tab.addEventListener('message', ({ data }) => { const m = JSON.parse(data); replies.get(m.id)?.(m.result?.result?.value); replies.delete(m.id); });
  const inTab = (expression) => new Promise((done) => { replies.set(++call, done); tab.send(JSON.stringify({ id: call, method: 'Runtime.evaluate', params: { expression, awaitPromise: true, returnByValue: true } })); });
  await inTab(`(() => {
    const canvas = document.createElement('canvas');
    const pen = canvas.getContext('2d');
    window.parts = [];
    window.draw = async (jpeg) => {
      // Image.decode() never finishes in a hidden tab; createImageBitmap does.
      const img = await createImageBitmap(await (await fetch('data:image/jpeg;base64,' + jpeg)).blob());
      if (!window.recorder) {
        canvas.width = img.width; canvas.height = img.height; pen.drawImage(img, 0, 0);
        const stream = canvas.captureStream(0); // each picture is pushed by hand, so nothing depends on screen refresh
        window.push = () => stream.getVideoTracks()[0].requestFrame();
        window.recorder = new MediaRecorder(stream, { mimeType: 'video/webm' });
        window.recorder.ondataavailable = (e) => window.parts.push(e.data);
        window.recorder.start(1000);
        // A still screen sends no frames, so the last one is painted again to keep the time running.
        setInterval(() => { pen.drawImage(window.last, 0, 0, canvas.width, canvas.height); window.push(); }, 100);
      }
      window.last = img;
      pen.drawImage(img, 0, 0, canvas.width, canvas.height);
      window.push();
    };
    window.drain = () => new Promise((done) => {
      const reader = new FileReader(); reader.onload = () => done(reader.result.split(',')[1] ?? '');
      reader.readAsDataURL(new Blob(window.parts.splice(0)));
    });
  })()`);
  const save = async () => appendFileSync(path, Buffer.from((await inTab('window.drain()')) ?? '', 'base64'));
  frames = (jpeg) => inTab(`window.draw(${JSON.stringify(jpeg)})`);
  await send('Page.enable');
  await send('Page.startScreencast', { format: 'jpeg', quality: 60, maxWidth: 1280, maxHeight: 900 });
  const timer = setInterval(save, 3000);
  return async () => {
    clearInterval(timer);
    await send('Page.stopScreencast');
    await inTab('new Promise((done) => { if (!window.recorder) return done(); window.recorder.onstop = () => setTimeout(done, 200); window.recorder.stop(); })');
    await save();
    await send('Target.closeTarget', { targetId });
    console.log(`video: ${path}`);
  };
}
const stopVideo = await record(VIDEO_DIR);
await settle(); // the first picture arrives after the recorder starts
process.once('uncaughtException', async (error) => { console.error(error.message); await stopVideo(); process.exit(1); });
if (!(await signedIn())) throw new Error('sign in on that window first');
await send('Network.enable');
await send('Runtime.enable');
const links = `[...document.querySelectorAll('.mantine-AppShell-navbar .mantine-NavLink-root')]`;
const screens = await run(`${links}.map((a) => a.querySelector('.mantine-NavLink-label')?.textContent.trim() ?? '')`);
if (!screens.length) throw new Error('no screens found in the navigation');

let visited = 0;
for (const [index, screen] of screens.entries()) {
  here = screen;
  console.log(`${index + 1}/${screens.length} ${screen}`);
  await run(`${links}[${index}]?.click()`);
  await settle();
  const seen = new Set();
  // Tabs opened inside a tab join the list; a repeated name is visited once per screen.
  for (let queue = await tabs(); queue.length; queue = (await tabs()).filter((t) => !seen.has(t))) {
    const name = queue[0];
    seen.add(name);
    here = `${screen} > ${name}`;
    await openTab(name);
    await settle();
    visited += 1;
  }
  if (!(await signedIn())) throw new Error(`the sign-in ran out at ${here}; sign in and run it again`);
}
// ---- Stacks Watch (docs/stacks-watch-observability-plan.html). An absent feature fails; nothing is skipped. ----
const check = async (rule, body) => {
  here = rule;
  try {
    await body();
    console.log(`ran ${rule}`);
  } catch (error) {
    report(`${rule}: ${error.message.split('\n')[0]}`);
  }
};
const must = (ok, message) => { if (!ok) throw new Error(message); };

// The same token hand-off and headers the portal itself uses, so the proxy swaps in the cookie token.
const api = async (path) => {
  const reply = await run(`(async () => {
    const handoff = await fetch('/auth/session', { method: 'POST' });
    if (!handoff.ok) return { status: handoff.status };
    const token = (await handoff.json()).data.accessToken;
    const claims = JSON.parse(atob(token.split('.')[1].replaceAll('-', '+').replaceAll('_', '/')));
    const res = await fetch(${JSON.stringify(path)}, { headers: { Authorization: 'Bearer ' + token, 'X-Tenant-ID': claims.tenantId } });
    return { status: res.status, tenant: claims.tenantId, body: await res.json().catch(() => null) };
  })()`);
  must(reply?.status === 200, `GET ${path.split('?')[0]} answered ${reply?.status}`);
  return reply;
};
const sql = (query, tenant = '') => {
  must(DATABASE_URL, 'set DATABASE_URL (used read-only) to compare with Postgres');
  return execFileSync('psql', [DATABASE_URL, '-XtA', '-v', 'ON_ERROR_STOP=1', '-v', `tenant=${tenant}`], {
    input: query, encoding: 'utf8', env: { ...process.env, PGOPTIONS: '-c default_transaction_read_only=on' },
  }).split('\n').filter(Boolean);
};
const published = (feature, method, path) => {
  const spec = readFileSync(new URL(`../../src/api/contracts/openapi/${feature}/v1/openapi.yaml`, import.meta.url), 'utf8');
  const block = spec.split(/\n(?= {2}\/)/).find((part) => part.startsWith(`  ${path}:`));
  must(block && new RegExp(`\\n {4}${method}:`).test(block), `${method.toUpperCase()} ${path} is not in the ${feature} OpenAPI`);
};

// Card titles are the names the plan gives them.
const CARDS = {
  'Service status': /service status/i, 'Error budget': /error budget/i, 'Active incidents': /active incidents/i,
  'Hot hosts': /hot hosts/i, Latency: /latency/i, Uptime: /uptime/i, 'On-call': /on[- ]call/i, Regions: /region/i,
};
const openOverview = async () => {
  const at = screens.indexOf('Observability');
  must(at >= 0, 'no Observability screen in the navigation');
  await run(`${links}[${at}]?.click()`);
  await settle();
  must((await tabs()).includes('Overview'), 'Observability has no Overview tab');
  await openTab('Overview');
  await settle();
};
const card = async (name) => {
  await openOverview();
  const text = await run(`[...document.querySelectorAll('.mantine-Card-root, .mantine-Paper-root')]
    .filter((c) => c.offsetParent && ${CARDS[name]}.test(c.innerText.split('\\n')[0]))[0]?.innerText ?? ''`);
  must(text, `no "${name}" card on Observability > Overview`);
  return text;
};

for (const name of Object.keys(CARDS)) {
  await check(`BR-SW-04 ${name} card exists with a UTC stamp`, async () => must(/UTC/.test(await card(name)), 'no UTC "as of" stamp'));
}
await check('BR-VIEW-02 time ranges offered', async () => {
  await openOverview();
  const shown = await run('document.body.innerText');
  const missing = ['1h', '6h', '24h', '7d', '30d'].filter((range) => !new RegExp(`\\b${range}\\b`).test(shown));
  must(!missing.length, `missing ${missing.join(', ')}`);
});

for (const [rule, feature, method, path] of [
  ['BR-VIEW-01', 'centralized-observability', 'get', '/api/v1/observability/views'],
  ['BR-VIEW-01', 'centralized-observability', 'post', '/api/v1/observability/views'],
  ['BR-SVC-01', 'centralized-observability', 'get', '/api/v1/observability/overview/service-status'],
  ['BR-HOST-01', 'centralized-observability', 'get', '/api/v1/observability/overview/hot-hosts'],
  ['BR-LAT-01', 'centralized-observability', 'get', '/api/v1/observability/overview/latency'],
  ['BR-UPT-01', 'centralized-observability', 'get', '/api/v1/observability/overview/uptime'],
  ['BR-STS-02', 'centralized-observability', 'get', '/api/v1/observability/status-pages'],
  ['BR-INC-03', 'incident-management', 'post', '/api/v1/incidents/{incidentId}/timeline'],
  ['BR-ONC-02', 'incident-management', 'get', '/api/v1/incidents/oncall/current'],
]) await check(`${rule} ${method.toUpperCase()} ${path} published`, () => published(feature, method, path));

for (const table of ['saved_views', 'daily_uptime_rollups', 'status_pages', 'status_page_components', 'status_page_share_tokens', 'probe_regions']) {
  await check(`BR-SW-02 ${table} forces row level security`, () => {
    const rows = sql(`select relrowsecurity and relforcerowsecurity from pg_class c join pg_namespace n on n.oid = relnamespace
      where nspname = 'centralized_observability' and relname = '${table}';`);
    must(rows.length, 'table does not exist');
    must(rows[0] === 't', 'row level security is not enabled and forced');
  });
}

await check('BR-INC-02 database allows the monitoring state', () => must(
  sql("select pg_get_constraintdef(oid) from pg_constraint where conname = 'incidents_state_ck';").join().includes("'monitoring'"),
  'incidents_state_ck has no monitoring'));

await check('BR-INC-01 open incidents: badge, order, API and database agree', async () => {
  let page = await api('/api/v1/incidents');
  const { tenant } = page;
  const all = [...page.body.data];
  while (page.body.meta?.page?.nextCursor) {
    page = await api(`/api/v1/incidents?cursor=${encodeURIComponent(page.body.meta.page.nextCursor)}`);
    all.push(...page.body.data);
  }
  const stored = sql("select id from incident_management.incidents where tenant_id = :'tenant' and state <> 'resolved' order by severity, opened_at;", tenant);
  const open = new Map(all.filter((i) => i.state !== 'resolved').map((i) => [i.incidentId, i]));
  must(open.size === stored.length && stored.every((key) => open.has(key)), `API has ${open.size} open, database has ${stored.length}`);
  const text = await card('Active incidents');
  must(new RegExp(`\\b${stored.length}\\b`).test(text.split('\n').slice(0, 3).join(' ')), `badge does not show ${stored.length}`);
  let from = 0;
  for (const key of stored) {
    const { title } = open.get(key);
    const at = Math.max(text.indexOf(key, from), title ? text.indexOf(title, from) : -1);
    must(at >= 0, `${key} is missing or out of severity/age order`);
    from = at + 1;
  }
  // BR-INC-04: the incident record has no commander yet, so every open one must read Unassigned.
  if (stored.length) must(/Unassigned/.test(text), 'BR-INC-04 no "Unassigned" commander');
});

await check('BR-INC-05 resolved since UTC midnight listed', async () => {
  const { tenant } = await api('/api/v1/incidents');
  const rows = sql("select id || chr(9) || title || chr(9) || severity from incident_management.incidents where tenant_id = :'tenant' and resolved_at >= date_trunc('day', now(), 'UTC');", tenant);
  const text = await card('Active incidents');
  must(rows.length, 'no incident was resolved today for this tenant, so the footer cannot be proven');
  for (const row of rows) {
    const [key, title, severity] = row.split('\t');
    must((text.includes(key) || text.includes(title)) && text.toLowerCase().includes(severity), `${key} (${severity}) is not listed`);
  }
});

await check('BR-SVC-01 no samples never reads as operational', async () => {
  const { tenant } = await api('/api/v1/incidents');
  const [samples] = sql("select count(*) from centralized_observability.health_check_results where tenant_id = :'tenant' and checked_at > now() - interval '5 minutes';", tenant);
  const text = await card('Service status');
  must(samples === '0', `there are ${samples} recent samples, so the UNKNOWN case cannot be proven now`);
  must(!/operational/i.test(text) || /unknown/i.test(text), 'shows OPERATIONAL with zero samples');
});

// Listed so a green run can never hide them.
for (const [rules, why] of [
  ['BR-VIEW-01/03 saved view create, reload, share, other-tenant 404', 'no screen or schema yet; the plan has no DELETE route to remove an e2e view; needs a second tenant sign-in'],
  ['BR-VIEW-04 and BR-SW-08 independent card failure', 'a real slow or failing dependency is needed; responses are never faked'],
  ['BR-SVC-01..03 thresholds, worst-first strip, cadence; BR-SW-07', 'service-status response schema not published'],
  ['BR-SLO-01..05 budget values and freeze parity', 'card layout and summary fields not published'],
  ['BR-INC-03 post update from screen, resolved is immutable', 'no screen control yet; incidents cannot be deleted, so the owner must name an e2e incident'],
  ['BR-HOST-01..04 ranking, alert line, missing metrics', 'hot-hosts response schema not published'],
  ['BR-LAT-01..05 series, delta, overlays', 'latency response schema not published'],
  ['BR-UPT-01..05 colours, percentage, 100 ms', 'uptime response schema not published'],
  ['BR-ONC-01..05 provider, coverage, page counts', 'on-call response schema not published; no real pages are ever sent'],
  ['BR-REG-01..05 probes and map', 'Phase 3: no routes; needs a real regional runner'],
  ['BR-STS-01..04 visibility, revoke, no internal notes', 'status page schema not published'],
  ['BR-SW-03 UTC buckets, BR-SW-05 RBAC and audit, BR-SW-06 deep links', 'needs published screens and a read-only account'],
]) report(`NOT AUTOMATED ${rules}: ${why}`);
await stopVideo();
ws.close();

for (const [text, where] of problems) console.log(`${text}\n    on ${[...new Set(where)].slice(0, 3).join(', ')}`);
console.log(`${screens.length} screens, ${visited} tabs, ${problems.size} different problems`);
process.exit(problems.size ? 1 : 0);
