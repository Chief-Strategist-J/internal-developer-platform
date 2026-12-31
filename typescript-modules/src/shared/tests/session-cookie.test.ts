import { test } from "node:test";
import assert from "node:assert/strict";
import { NextRequest, NextResponse } from "next/server";
import { pageToken, setTokenCookie, TOKEN_COOKIE } from "../../app/auth/oidc";
import { proxy } from "../../proxy";

const claims = Buffer.from(JSON.stringify({ tenantId: "t", exp: 4102444800 })).toString("base64url");
const token = `header.${claims}.signature`;

// Header the proxy hands to the backend, as Next encodes request-header overrides.
function upstream(path: string, sent: string | undefined, cookie: boolean): string | null {
  const headers = new Headers(sent ? { authorization: sent } : {});
  if (cookie) headers.set("cookie", `${TOKEN_COOKIE}=${token}`);
  return proxy(new NextRequest(`http://localhost${path}`, { method: "POST", headers })).headers.get("x-middleware-request-authorization");
}

test("the page's copy of the token keeps the claims and drops the signature", () => {
  assert.ok(pageToken(token).startsWith(`header.${claims}.`));
  assert.ok(!pageToken(token).includes("signature"));
});

test("the token cookie is HttpOnly, SameSite=strict and expires with the token", () => {
  const res = new NextResponse();
  setTokenCookie(res, token, true);
  const cookie = res.cookies.get(TOKEN_COOKIE);
  assert.equal(cookie?.httpOnly, true);
  assert.equal(cookie?.sameSite, "strict");
  assert.equal(new Date(cookie?.expires ?? 0).getTime(), 4102444800_000);
});

test("the cookie token is attached only when the page sends its own copy", () => {
  assert.equal(upstream("/api/v1/services", `Bearer ${pageToken(token)}`, true), `Bearer ${token}`);
  assert.equal(upstream("/api/v1/services", undefined, true), null);
  assert.equal(upstream("/api/v1/services", "Bearer other.client.token", true), "Bearer other.client.token");
  assert.equal(upstream("/api/v1/services", `Bearer ${pageToken(token)}`, false), `Bearer ${pageToken(token)}`);
});
