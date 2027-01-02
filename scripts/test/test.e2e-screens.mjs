// Deploys, rolls back and runs every rollout strategy by operating the portal in a signed-in browser tab, verified with kubectl.
// Then opens every screen and tab and reports failed API requests and page errors.
// Then checks docs/stacks-watch-observability-plan.html: screen against the real API and read-only SQL.
import { execFileSync, spawn } from 'node:child_process';
import { readFileSync } from 'node:fs';

const { DATABASE_URL, PORTAL_URL, CDP_URL, SCREEN_SETTLE_MS, VIDEO_DIR, FFMPEG, KUBE_CONTEXT, ROLLOUT_WAIT_MS, VIDEO_WIDTH, VIDEO_HEIGHT, VIDEO_JPEG_QUALITY, VIDEO_BITRATE } = process.env;
let frames;
if (!PORTAL_URL || !CDP_URL || !SCREEN_SETTLE_MS || !VIDEO_DIR || !FFMPEG || !KUBE_CONTEXT || !ROLLOUT_WAIT_MS || !VIDEO_WIDTH || !VIDEO_HEIGHT || !VIDEO_JPEG_QUALITY || !VIDEO_BITRATE) throw new Error('run it with: scripts/run/dev.sh e2e');

const pages = await fetch(`${CDP_URL}/json`).then((r) => r.json()).catch(() => []);
const page = pages.find((p) => p.type === 'page' && p.url.startsWith(PORTAL_URL));
if (!page) throw new Error(`no window on ${PORTAL_URL} with remote debugging at ${CDP_URL}`);

const ws = new WebSocket(page.webSocketDebuggerUrl);
await new Promise((done, fail) => { ws.addEventListener('open', done); ws.addEventListener('error', fail); });
ws.addEventListener('close', () => { if (!ws.finished) { console.error('the test browser window closed'); process.exit(1); } });
let id = 0;
let here = 'start';
const waiting = new Map();
const problems = new Map();
const report = (message) => {
  const text = message.replace(/eyJ[\w.-]+/g, '<token>'); // a sign-in token is never written to the log
  if (!problems.has(text)) console.log(`FAIL ${text} (on ${here})`);
  problems.set(text, [...(problems.get(text) ?? []), here]);
};
ws.addEventListener('message', ({ data }) => {
  const { id: reply, result, method, params } = JSON.parse(data);
  if (reply) {
    const done = waiting.get(reply);
    waiting.delete(reply);
    if (typeof done === 'function') done(result);
  }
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
// A value written into page code: JSON, with the characters that could end the script or a line escaped.
const q = (value) => JSON.stringify(value).replace(/[<>/\u2028\u2029]/g, (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, '0')}`);
const settle = () => new Promise((done) => setTimeout(done, Number(SCREEN_SETTLE_MS)));

const signedIn = () => run(`Number(JSON.parse(localStorage.getItem('idp-session') || 'null')?.until) > Date.now()`);
const tabs = () => run(`[...document.querySelectorAll('[role=tab]')].filter((t) => t.offsetParent && !t.disabled).map((t) => (t.querySelector('p') ?? t).textContent.trim())`);
const openTab = (name) => run(`[...document.querySelectorAll('[role=tab]')].find((t) => t.offsetParent && (t.querySelector('p') ?? t).textContent.trim() === ${q(name)})?.click()`);

// The one portal tab is screencast and ffmpeg encodes the frames: no second window is opened.
async function record(dir) {
  const path = `${dir}/idp-e2e-${new Date().toISOString().replace(/[:.]/g, '-')}.webm`;
  const encoder = spawn(FFMPEG, ['-loglevel', 'error', '-f', 'image2pipe', '-c:v', 'mjpeg', '-framerate', '10', '-i', 'pipe:0', '-c:v', 'libvpx-vp9', '-deadline', 'realtime', '-cpu-used', '8', '-b:v', VIDEO_BITRATE, '-vf', 'pad=ceil(iw/2)*2:ceil(ih/2)*2', path], { stdio: ['pipe', 'ignore', 'inherit'] });
  const done = new Promise((resolve) => encoder.on('close', resolve));
  encoder.stdin.on('error', () => {}); // a dead encoder is reported by its exit code, not by a crash mid-run
  let last;
  frames = (jpeg) => { last = Buffer.from(jpeg, 'base64'); };
  await send('Page.enable');
  const size = { width: Number(VIDEO_WIDTH), height: Number(VIDEO_HEIGHT) };
  await send('Emulation.setDeviceMetricsOverride', { ...size, deviceScaleFactor: 1, mobile: false });
  await send('Page.startScreencast', { format: 'jpeg', quality: Number(VIDEO_JPEG_QUALITY), maxWidth: size.width, maxHeight: size.height });
  // A still screen sends no frames, so the last one is written again to keep the time running.
  const timer = setInterval(() => { if (last) encoder.stdin.write(last); }, 100);
  return async () => {
    clearInterval(timer);
    await send('Page.stopScreencast');
    await send('Emulation.clearDeviceMetricsOverride');
    encoder.stdin.end();
    console.log((await done) === 0 ? `video: ${path}` : 'FAIL the video encoder failed');
  };
}
// A tab behind another never runs dropdown transitions, so its options stay hidden: the tab is told it has focus.
await send('Emulation.setFocusEmulationEnabled', { enabled: true });
const stopVideo = await record(VIDEO_DIR);
// A screen left crashed by an earlier run has no navigation, so the one tab is loaded fresh.
// A dev server compiles on first load, so the navigation is waited for, not assumed after a fixed pause.
const fresh = async () => {
  await send('Page.navigate', { url: PORTAL_URL });
  for (let i = 0; i < 24; i += 1) {
    await settle();
    if (await run(`document.querySelector('.mantine-AppShell-navbar .mantine-NavLink-root') !== null || [...document.querySelectorAll('button')].some((b) => b.textContent.trim() === 'Sign in')`)) break;
  }
  await settle();
};
await fresh();
process.once('uncaughtException', async (error) => { console.error(error.message); await stopVideo(); process.exit(1); });
if (!(await signedIn())) {
  const { E2E_USERNAME: user, E2E_PASSWORD: password } = process.env;
  if (!user || !password) throw new Error('sign in on that window, or set E2E_USERNAME and E2E_PASSWORD');
  await run(`[...document.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Sign in')?.click()`);
  await settle(); await settle(); await settle();
  await run(`(() => { const u = document.querySelector('#username'), p = document.querySelector('#password'); if (!p) return; if (u && u.type !== 'hidden') u.value = ${q(user)}; p.value = ${q(password)}; p.form.requestSubmit(); })()`);
  await settle(); await settle(); await settle();
  if (!(await signedIn())) throw new Error('sign-in did not complete');
}
await send('Network.enable');
await send('Runtime.enable');
const links = `[...document.querySelectorAll('.mantine-AppShell-navbar .mantine-NavLink-root')]`;
const screens = await run(`${links}.map((a) => a.querySelector('.mantine-NavLink-label')?.textContent.trim() ?? '')`);
if (!screens.length) throw new Error('no screens found in the navigation');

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
    const res = await fetch(${q(path)}, { headers: { Authorization: 'Bearer ' + token, 'X-Tenant-ID': claims.tenantId } });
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

// ---- Deploy, roll back and every rollout strategy, through the portal's own forms; verified with read-only GETs and kubectl. ----
must(KUBE_CONTEXT.startsWith('kind-'), `refusing to touch ${KUBE_CONTEXT}: this test only runs against a local kind cluster`);
const pause = (ms) => new Promise((done) => setTimeout(done, ms));
const until = async (what, probe, ms = Number(SCREEN_SETTLE_MS) * 12) => {
  const end = Date.now() + ms;
  for (;;) {
    let last;
    const value = await Promise.resolve().then(probe).catch((error) => { last = error.message.split('\n')[0]; });
    if (value) return value;
    must(Date.now() < end, `timed out waiting for ${what}${last ? `: ${last}` : ''}`);
    await pause(Number(SCREEN_SETTLE_MS) / 5);
  }
};
// Everything below looks only at what is visible, inside the topmost dialog when one is open.
const ui = (body) => run(`(() => {
  const shown = (e) => e.getClientRects().length > 0;
  const norm = (s) => String(s).toLowerCase().replace(/[^a-z0-9]/g, '');
  const top = [...document.querySelectorAll('[role=dialog]')].filter(shown).pop() ?? document;
  const best = (list, text, of) => list.find((e) => norm(of(e)) === norm(text)) ?? list.find((e) => norm(of(e)).startsWith(norm(text)));
  const field = (label) => best([...top.querySelectorAll('input, textarea')].filter((i) => shown(i) && i.labels?.[0]), label, (i) => i.labels[0].textContent);
  const click = (e) => { e.scrollIntoView({ block: 'center' }); e.click(); return true; };
  ${body}
})()`);
const alerts = () => ui(`return [...top.querySelectorAll('[role=alert]')].filter(shown).map((e) => e.innerText.replaceAll('\\n', ' ')).join(' | ').slice(0, 400);`);
const explain = async (error) => { const shownAlerts = await alerts(); throw new Error(shownAlerts ? `${error.message}; the screen says: ${shownAlerts}` : error.message); };
const press = (text, scope = 'top') => until(`the "${text}" control`, () => ui(`
  const root = ${scope};
  const hit = root && best([...root.querySelectorAll('button, [role=tab]')].filter((b) => shown(b) && !b.disabled), ${q(text)}, (b) => b.textContent);
  return hit ? click(hit) : false;`)).catch(explain);
const pressRow = (key, text) => press(text, `[...top.querySelectorAll('tr')].find((row) => row.innerText.includes(${q(key)}))`);
const pick = async (label, wanted) => {
  const state = await until(`the "${label}" field`, () => ui(`
    const input = field(${q(label)});
    if (!input || input.disabled) return null;
    if (${q(wanted)} && norm(input.value).startsWith(norm(${q(wanted)}))) return 'set';
    input.scrollIntoView({ block: 'center' }); input.focus(); input.click();
    return 'open';`)).catch(explain);
  if (state === 'set') return;
  // The form may fill the field while its list is open; clicking the selected option again would clear it.
  await until(`"${wanted || 'any option'}" in the "${label}" list`, () => ui(`
    const input = field(${q(label)});
    if (${q(wanted)} && input && norm(input.value).startsWith(norm(${q(wanted)}))) { input.blur(); return true; }
    const id = input?.getAttribute('aria-controls');
    const options = [...((id && document.getElementById(id)) || document).querySelectorAll('[role=option]')].filter((o) => shown(o) && !o.textContent.startsWith('+'));
    const hit = ${q(wanted)} ? best(options, ${q(wanted)}, (o) => o.textContent) : options[0];
    return hit ? click(hit) : false;`)).catch(explain);
  await pause(Number(SCREEN_SETTLE_MS) / 5);
};
const fill = async (label, value) => {
  await until(`the "${label}" field`, () => ui(`const input = field(${q(label)}); if (!input) return false; input.scrollIntoView({ block: 'center' }); input.focus(); input.select(); return true;`));
  await send('Input.insertText', { text: String(value) });
};
const enter = async () => { for (const type of ['keyDown', 'keyUp']) await send('Input.dispatchKeyEvent', { type, key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 }); };
const go = async (screen) => {
  const at = screens.indexOf(screen);
  must(at >= 0, `no "${screen}" screen in the navigation`);
  await run(`${links}[${at}]?.click()`);
  await settle();
  await press('Console'); // a feature screen opens on its overview; the forms are on the second tab
  await settle();
};
const manual = async (tab) => {
  await fresh();
  await go('Deployments');
  for (const name of ['Manual deploy', 'Build from your code', tab]) await press(name);
};

const get = async (path) => (await api(path)).body.data;
const runs = () => get('/api/v1/deployments?limit=100');
const kube = (...args) => JSON.parse(execFileSync('kubectl', ['--context', KUBE_CONTEXT, ...args, '-o', 'json'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }));
// A form or button press counts only when a new run appears.
const started = async (action) => {
  const before = new Set((await runs()).map((r) => r.id));
  await action();
  return until('a new deployment run', async () => (await runs()).find((r) => !before.has(r.id))).catch(explain);
};
const finished = async (id) => {
  const done = await until(`run ${id} to finish`, async () => {
    const current = await get(`/api/v1/deployments/${id}`);
    return ['READY', 'FAILED', 'BLOCKED'].includes(current.status) && current;
  }, Number(ROLLOUT_WAIT_MS));
  const bad = done.stages?.find((stage) => stage.status === 'FAILED');
  must(done.status === 'READY', `run ${id} is ${done.status}: ${bad ? `${bad.stage}: ${bad.message?.slice(-300)}` : done.failure_reason}`);
  return done;
};
// The cluster must run exactly what the run says: same image and every replica ready.
const running = async (wanted, stamped = true) => {
  const image = `${wanted.image_repository}@${wanted.image_digest}`;
  const own = new RegExp(`^${wanted.service_name}-[a-z0-9]+-[a-z0-9]{5}$`); // leaves canary pods out
  const workload = await until(`${wanted.replicas} ready pod(s) of ${wanted.service_name} on ${image}`, () => {
    const found = kube('-n', wanted.namespace, 'get', 'deployment', wanted.service_name);
    const pods = kube('-n', wanted.namespace, 'get', 'pods').items.filter((p) => own.test(p.metadata.name) && !p.metadata.deletionTimestamp);
    const live = pods.filter((p) => p.spec.containers[0].image === image && p.status.containerStatuses?.every((c) => c.ready));
    return found.spec.template.spec.containers[0].image === image && live.length === wanted.replicas && pods.length === wanted.replicas && found;
  }, Number(ROLLOUT_WAIT_MS));
  must(!stamped || workload.spec.template.metadata.annotations?.['idp.platform/deploy-run-id'] === wanted.id, `pods are not stamped with run ${wanted.id}`);
  console.log(`  ${wanted.namespace}/${wanted.service_name}: ${wanted.replicas}/${wanted.replicas} ready on ${image.slice(0, 60)}`);
};

here = 'deploy inputs';
const history = await runs().catch((error) => { report(error.message); return []; });
const last = history.find((r) => r.status === 'READY' && r.repository_id && r.commit_sha && r.dockerfile_path);
// A second source taken from history, so that every deploy visibly changes the image.
const other = last && history.find((r) => r.status === 'READY' && r.service_name === last.service_name && r.environment === last.environment && r.repository_id === last.repository_id && r.commit_sha && r.commit_sha !== last.commit_sha);
let current;
let original;
if (!last) report('deploy: no succeeded run built from a repository to take inputs from; deploy once from the portal');
else {
  await check('DEPLOY inputs: note what the cluster runs now', async () => {
    const live = kube('-n', last.namespace, 'get', 'deployment', last.service_name).spec.template;
    const found = history.find((r) => r.id === live.metadata.annotations?.['idp.platform/deploy-run-id']);
    must(found, `the running ${last.service_name} does not name a run in history, so it could not be restored; nothing is deployed`);
    must(last.namespace === last.environment, `the deploy form sets the namespace to the environment, but the service runs in ${last.namespace} for ${last.environment}`);
    original = found;
    console.log(`  will restore run ${original.id}: ${live.spec.containers[0].image.slice(0, 80)}`);
  });
}
if (original) {
  const formDeploy = (source, plan) => started(async () => {
    const repo = (await get('/api/v1/source-control/repositories')).find((r) => r.repositoryId === source.repository_id);
    must(repo, `repository ${source.repository_id} is no longer registered under Source control`);
    await api(`/api/v1/source-control/repositories/${repo.repositoryId}/branches`).catch((error) => {
      throw new Error(`${error.message}, so nothing can be built; if the saved GitHub token can no longer be read, enter it again under "Connect GitHub"`);
    });
    await manual('Build and deploy');
    await pick('Repository', `${repo.owner}/${repo.name}`);
    await pick('Branch', source.ref);
    await pick('Commit', source.commit_sha.slice(0, 8));
    await until(`the Dockerfile ${source.dockerfile_path} to be selected`, () => ui(`
      const radios = [...top.querySelectorAll('[role=radio]')].filter(shown);
      const hit = radios.find((r) => r.innerText.includes(${q(source.dockerfile_path)})) ?? (radios.length === 1 ? radios[0] : null);
      if (!hit) return false;
      if (hit.getAttribute('aria-checked') === 'true') return true;
      click(hit); return false;`)).catch(explain);
    await press('Next step');
    await press('Next step');
    await pick('Service', last.service_name);
    await pick('Environment', last.environment);
    await fill('Port', last.port);
    if (plan) await pick('Strategy plan', `${plan.name} (`);
    await press('Deploy service');
  });
  await check('DEPLOY build the image on the platform from the portal form', async () => {
    current = await finished((await formDeploy(last)).id);
    await running(current);
  });
  await check('ROLLBACK deploy another commit, then roll back from Run History', async () => {
    must(current, 'the first deploy did not succeed');
    must(other, 'only one commit of this service has ever succeeded, so a rollback cannot be shown');
    const changed = await finished((await formDeploy(other)).id);
    await running(changed);
    const back = await finished((await started(async () => {
      await manual('Run History');
      await pressRow(changed.id, 'Roll back to the previous good version');
      await pick('Reason', '');
      await press('Roll back');
    })).id);
    must(back.rolled_back_from_run_id === changed.id, 'the rollback run does not name the run it rolled back');
    must(back.image_digest === current.image_digest && back.replicas === current.replicas, `rolled back to ${back.image_digest} x${back.replicas}, expected ${current.image_digest} x${current.replicas}`);
    await running(back);
    current = back;
  });

  const catalog = await get('/api/v1/deployment-strategies/catalog').catch((error) => { report(error.message); return []; });
  for (const strategy of catalog.filter((s) => s.planStrategyType)) {
    await check(`STRATEGY ${strategy.key}`, async () => {
      must(current && other, 'needs a successful deploy and a second commit');
      const plans = await get('/api/v1/deployment-strategies/plans');
      let plan = plans.find((p) => p.strategyType === strategy.planStrategyType);
      if (!plan) {
        // No value is made up: a missing type copies the numbers of a plan the user already has.
        const like = plans[0];
        must(like, 'no rollout plan exists to copy values from; create one under Deployment strategies');
        await fresh();
        await go('Deployment strategies');
        await press('Rollout strategies');
        await fill('Plan name', `e2e-${strategy.key}`);
        await pick('Strategy type', strategy.planStrategyType);
        await fill('Initial traffic weight', like.steps[0].weightPct);
        await fill('Pause between steps', like.steps[0].pauseDuration / 1e9);
        await fill('Failure threshold', like.failureThreshold);
        await fill('Minimum samples', like.minSamples);
        await fill('Replicas', like.replicas);
        for (const metric of like.steps[0].metrics ?? []) { await fill('Metrics', metric); await enter(); }
        await press('Create plan');
        plan = await until(`the new plan e2e-${strategy.key}`, async () => (await get('/api/v1/deployment-strategies/plans')).find((p) => p.name === `e2e-${strategy.key}`)).catch(explain);
        console.log(`  created plan ${plan.name} (the portal has no delete for plans)`);
      }
      const source = current.commit_sha === other.commit_sha ? last : other;
      const rollouts = () => get('/api/v1/deployment-strategies/rollouts');
      const before = new Set((await rollouts()).map((r) => r.id));
      const deployed = await finished((await formDeploy(source, plan)).id);
      const name = deployed.service_name;
      const seen = await until(`Deployment ${name}-canary, DestinationRule and VirtualService ${name}`, () => {
        kube('-n', deployed.namespace, 'get', 'deployment', name);
        kube('-n', deployed.namespace, 'get', 'deployment', `${name}-canary`);
        const subsets = kube('-n', deployed.namespace, 'get', 'destinationrules.networking.istio.io', name).spec.subsets.map((s) => s.name);
        must(subsets.includes('stable') && subsets.includes('canary'), `DestinationRule subsets are ${subsets.join(', ')}`);
        const routes = kube('-n', deployed.namespace, 'get', 'virtualservices.networking.istio.io', name).spec.http[0].route;
        must(routes.some((r) => r.weight !== undefined), 'the VirtualService has no weights');
        return routes.map((r) => `${r.destination.subset} ${r.weight ?? 0}%`).join(', ');
      });
      console.log(`  traffic: ${seen}`);
      await go('Deployment strategies');
      const end = await until('the rollout to end', async () => (await rollouts()).find((r) => !before.has(r.id) && r.workloadId === name && ['COMPLETED', 'ABORTED'].includes(r.status)), Number(ROLLOUT_WAIT_MS));
      await press('Refresh');
      must(end.status === 'COMPLETED', `the rollout ended ${end.status}: ${end.errorMessage ?? ''}`);
      await running(deployed, false);
      current = deployed;
    });
  }

  await check('RESTORE the service to the image it ran before this test, from Run History', async () => {
    const live = kube('-n', original.namespace, 'get', 'deployment', original.service_name).spec;
    if (live.template.spec.containers[0].image === `${original.image_repository}@${original.image_digest}` && live.replicas === original.replicas) {
      console.log('  nothing to restore: the service still runs what it ran before');
      current = original;
      return;
    }
    const restored = await finished((await started(async () => {
      await manual('Run History');
      await pressRow(original.id, 'Start / restart');
      await press('Start / restart');
    })).id);
    await running(restored);
    must(restored.image_digest === original.image_digest, `restored by rebuild to ${restored.image_digest}, the original was ${original.image_digest}`);
    current = restored;
  });
}
await check('AUTOMATED-ROLLBACK offers a target for the current run', async () => {
  must(current, 'no run from this test');
  const found = await get(`/api/v1/automated-rollback/rollbacks/targets?deployRunId=${current.id}`);
  must(found.target?.imageDigest, `no rollback target: ${found.reason ?? ''}`);
});
await check('GITOPS an application has been reconciled', async () => {
  await go('GitOps Reconciliation');
  must((await get('/api/v1/reconciliations')).length, 'no Argo CD application was ever chosen in the portal, so nothing can be reconciled; run one from this screen');
});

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
    if (await run(`document.body.innerText.includes('This page could not be displayed')`)) {
      report(`the portal crashed drawing this screen`);
      await fresh();
      await run(`${links}[${index}]?.click()`);
      await settle();
    }
  }
  if (!(await signedIn())) throw new Error(`the sign-in ran out at ${here}; sign in and run it again`);
}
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

for (const table of ['saved_views', 'daily_uptime_rollups', 'status_pages', 'status_page_share_links', 'probe_regions']) {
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

// Every GET without a path parameter in the published contract: a server error or no answer in time is a failure.
here = 'api sweep';
const contract = readFileSync(new URL('../../src/api/contracts/openapi/v1.yaml', import.meta.url), 'utf8');
const gets = contract.split(/\n(?= {2}\/)/).filter((part) => /^ {2}\/[^{:]*:/.test(part) && /\n {4}get:/.test(part)).map((part) => part.trim().split(':\n')[0]);
const answers = await run(`(async () => {
  const token = (await (await fetch('/auth/session', { method: 'POST' })).json()).data.accessToken;
  const claims = JSON.parse(atob(token.split('.')[1].replaceAll('-', '+').replaceAll('_', '/')));
  const out = [];
  for (const path of ${q(gets)}) {
    const status = await fetch(path, { headers: { Authorization: 'Bearer ' + token, 'X-Tenant-ID': claims.tenantId }, signal: AbortSignal.timeout(${Number(SCREEN_SETTLE_MS) * 8}) }).then((r) => r.status, () => 0);
    out.push([path, status]);
  }
  return out;
})()`);
for (const [path, status] of answers) if (status === 0 || status >= 500) report(`API ${status || 'no answer'} GET ${path}`);
console.log(`api sweep: ${answers.length} GET paths, ${answers.filter(([, s]) => s === 200).length} answered 200`);

// Listed so a green run can never hide them.
for (const [rules, why] of [
  ['automated-rollback execution and GitOps sync', 'it opens a revert pull request in the real repository; that needs the owner to ask'],
  ['BR-VIEW-01/03 saved view create, reload, share, other-tenant 404', 'no screen or schema yet; the plan has no DELETE route to remove an e2e view; needs a second tenant sign-in'],
  ['BR-VIEW-04 and BR-SW-08 independent card failure', 'a real slow or failing dependency is needed; responses are never faked'],
  ['BR-SVC-01..03 thresholds, worst-first strip, cadence; BR-SW-07', 'service-status response schema not published'],
  ['BR-SLO-01..05 budget values and freeze parity', 'card layout and summary fields not published'],
  ['Quick deploy, SSH servers, ready-image app deployments, app rollouts, GitOps sync form', 'they need servers, applications or cluster values the user has to enter'],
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
ws.finished = true;
ws.close();

for (const [text, where] of problems) console.log(`${text}\n    on ${[...new Set(where)].slice(0, 3).join(', ')}`);
console.log(`${screens.length} screens, ${visited} tabs, ${problems.size} different problems`);
process.exit(problems.size ? 1 : 0);
