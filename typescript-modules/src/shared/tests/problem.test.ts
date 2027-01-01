/**
 * Unit and SSR rendering tests for problem payload parsing, error code formatting,
 * and semantic ProblemAlert / NoticeAlert rendering.
 */
import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { fieldErrorsOf, formatProblemCode, parseErrorMessage, parseProblemPayload } from "../errors/problem";
import { theme } from "../theme/theme";
import { NoticeAlert, ProblemAlert } from "../ui/problem-alert";

test("formatProblemCode converts uppercase snake codes to readable sentence labels", () => {
  assert.equal(formatProblemCode("VALIDATION_FAILED"), "Validation failed");
  assert.equal(formatProblemCode("PRECONDITION_FAILED"), "Precondition failed");
  assert.equal(formatProblemCode("SCI_KILL_SWITCH"), "Kill switch");
  assert.equal(formatProblemCode("SCI_UNSUPPORTED_CI"), "Unsupported CI");
  assert.equal(formatProblemCode("  "), "");
});

test("parseProblemPayload extracts title, detail, code, traceId, requestId, and 401 flag", () => {
  const parsed = parseProblemPayload(
    422,
    {
      title: "Unprocessable entity",
      detail: "Field regions is required",
      code: "VALIDATION_FAILED",
      traceId: "00-trace-abc",
      requestId: "req-123"
    },
    "Fallback detail"
  );
  assert.equal(parsed.title, "Unprocessable entity");
  assert.equal(parsed.detail, "Field regions is required");
  assert.equal(parsed.status, 422);
  assert.equal(parsed.code, "VALIDATION_FAILED");
  assert.equal(parsed.traceId, "00-trace-abc");
  assert.equal(parsed.requestId, "req-123");
  assert.equal(parsed.unauthenticated, false);

  const unauth = parseProblemPayload(401, null, "Sign in again");
  assert.equal(unauth.detail, "Sign in again");
  assert.equal(unauth.status, 401);
  assert.equal(unauth.unauthenticated, true);
});

test("parseErrorMessage extracts trailing trace and structured adapter metadata", () => {
  const simple = parseErrorMessage("Someone else changed this resource. (trace tr-412)");
  assert.equal(simple.message, "Someone else changed this resource.");
  assert.equal(simple.traceId, "tr-412");

  const structured = parseErrorMessage(
    "Validation failed: Bad input (HTTP 422 · Code: VALIDATION_FAILED · Trace: 00-abc · Request: req-9)"
  );
  assert.equal(structured.message, "Validation failed: Bad input");
  assert.equal(structured.status, 422);
  assert.equal(structured.code, "VALIDATION_FAILED");
  assert.equal(structured.traceId, "00-abc");
  assert.equal(structured.requestId, "req-9");
});

test("NoticeAlert renders red light badge and subdued monospace Trace without code pill or olive color", () => {
  const html = renderToStaticMarkup(
    React.createElement(
      MantineProvider,
      { theme },
      React.createElement(NoticeAlert, {
        notice: {
          ok: false,
          text: "One or more fields failed validation. (trace 00-trace-99)",
          code: "VALIDATION_FAILED",
          status: 422,
          traceId: "00-trace-99"
        }
      })
    )
  );

  assert.match(html, /role="alert"/);
  assert.match(html, /One or more fields failed validation\./);
  assert.ok(!html.includes("(trace 00-trace-99)"), "duplicate inline trace suffix must be stripped");
  assert.match(html, /Validation failed/);
  assert.match(html, /data-problem-code="VALIDATION_FAILED"/);
  assert.match(html, /data-variant="light"/);
  assert.ok(!html.includes('data-variant="outline"'), "must not render outline badge");
  assert.match(html, /--badge-color:var\(--mantine-color-red-/);
  assert.ok(!html.includes("--badge-color:var(--mantine-color-olive-"), "error badge must never use olive color");
  assert.match(html, /Trace: 00-trace-99/);
  assert.ok(!/<code\b/i.test(html), "must not render jarring <code> pill inside red alert");
  assert.match(html, /Copy trace ID/);
});

test("ProblemAlert renders orange warning severity for kill switch and clean red severity for errors", () => {
  const warnHtml = renderToStaticMarkup(
    React.createElement(
      MantineProvider,
      { theme },
      React.createElement(ProblemAlert, {
        severity: "warning",
        problem: {
          title: "Provider paused",
          detail: "Calls to providers are switched off right now.",
          code: "SCI_KILL_SWITCH",
          status: 503,
          traceId: "tr-503"
        }
      })
    )
  );
  assert.match(warnHtml, /Kill switch/);
  assert.match(warnHtml, /--badge-color:var\(--mantine-color-orange-/);
  assert.match(warnHtml, /Trace: tr-503/);
  assert.ok(!/<code\b/i.test(warnHtml));
});

test("fieldErrorsOf keys each Problem Details error by its request field", () => {
  const errors = [{ pointer: "#/windowChoicesMinutes/1", detail: "too long" }, { pointer: "/query/limit", detail: "too big" }, { detail: "no field" }];
  assert.deepEqual(fieldErrorsOf({ errors }), { windowChoicesMinutes: "too long", limit: "too big" });
  assert.deepEqual(fieldErrorsOf(null), {});
});
