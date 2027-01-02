import assert from "node:assert/strict";
import { test } from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { CARD_HEIGHT } from "../constants/overview.constants";
import { canRetry, httpError, problemFrom } from "../errors/problem";
import { ErrorState } from "../ui/problem-alert";
import { groupStates, WatchCard, type CardLoad } from "../ui/watch-card";

const draw = (node: React.ReactNode) => renderToStaticMarkup(<MantineProvider>{node}</MantineProvider>);
const card = (load: Partial<CardLoad<string>>) =>
  draw(<WatchCard title="Runs" icon={null} asOf={() => "2027-01-02T00:00:00Z"} load={{ loading: false, reload: () => undefined, ...load }}>{(d) => <p>{d}</p>}</WatchCard>);

test("a card reserves the same height loading, loaded, failed and not configured", () => {
  for (const html of [card({ loading: true }), card({ data: "ok" }), card({ error: { detail: "no" } }), card({ notConfigured: true })]) {
    assert.match(html, new RegExp(`min-height:calc\\(${CARD_HEIGHT.list / 16}rem`));
  }
});

test("problem details survive an adapter, and Retry shows only when sending again can work", () => {
  const problem = problemFrom(httpError(403, { title: "Forbidden", code: "FORBIDDEN", traceId: "abc", retryable: false }, "No access"));
  assert.deepEqual([problem.title, problem.code, problem.traceId, problem.retryable], ["Forbidden", "FORBIDDEN", "abc", false]);
  assert.equal(canRetry(problem), false);
  assert.equal(canRetry({ detail: "lost connection" }), true);
  assert.doesNotMatch(draw(<ErrorState problem={problem} onRetry={() => undefined} />), />Retry</);
  assert.match(draw(<ErrorState problem={{ detail: "busy", status: 503 }} onRetry={() => undefined} />), />Retry</);
});

test("raw server codes are worded and counted, given tones are kept", () => {
  assert.deepEqual(groupStates([{ state: "FAILED" }, { state: "FAILED" }, { state: "MFA on", tone: "green" }]).map((g) => [g.tone, g.count, g.state.length > 0]), [["red", 2, true], ["green", 1, true]]);
});
