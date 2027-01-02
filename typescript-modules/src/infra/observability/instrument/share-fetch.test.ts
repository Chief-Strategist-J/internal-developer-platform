import { test } from "node:test";
import assert from "node:assert/strict";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { shareInFlight } from "./share-fetch";

test("identical GETs in flight share one request; a write or a later read sends a new one", async () => {
  let hits = 0;
  const server = createServer((_req, res) => { res.end(String(++hits)); });
  await new Promise<void>((done) => server.listen(0, done));
  const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}/`;
  const shared = shareInFlight(fetch);
  const body = async (pending: Promise<Response>) => (await pending).text();

  const [a, b] = await Promise.all([body(shared(url)), body(shared(url))]);
  assert.equal(a, b);
  assert.equal(hits, 1);

  await body(shared(url));
  assert.equal(hits, 2);

  const before = shared(url);
  const write = shared(url, { method: "POST" });
  const after = shared(url);
  await Promise.all([body(before), body(write), body(after)]);
  assert.equal(hits, 5);

  await Promise.all([body(shared(url, { headers: { "X-Tenant-ID": "a" } })), body(shared(url, { headers: { "X-Tenant-ID": "b" } }))]);
  assert.equal(hits, 7);
  server.close();
});
