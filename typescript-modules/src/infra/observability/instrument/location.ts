/**
 * Stack-frame parser for OB-20 / OB-21 code location capture.
 * Uses OpenTelemetry current semantic attribute keys only:
 * `code.function.name`, `code.file.path`, `code.line.number`.
 * Produces repo-relative paths (never build-machine absolute paths).
 * Works across V8 (Node.js / Chromium), SpiderMonkey (Firefox), and WebKit (Safari).
 * Browser-safe: zero Node built-in imports.
 */

import { ATTRS, REPO_MODULE_PREFIX } from "./constants";
import type { CodeLocation, TelemetryAttributes } from "./types";

const V8_FRAME_WITH_FN = /^\s*at\s+(?:async\s+)?(?:new\s+)?(.+?)\s+\((.+):(\d+):(\d+)\)\s*$/;
const V8_FRAME_NO_FN = /^\s*at\s+(?:async\s+)?(.+):(\d+):(\d+)\s*$/;
const SPIDERMONKEY_WEBKIT_FRAME = /^\s*(.*)@(.+):(\d+):(\d+)\s*$/;

const INSTRUMENT_PATH_MARKER = "infra/observability/instrument/";

const INTERNAL_INSTRUMENT_FUNCTIONS: ReadonlySet<string> = new Set([
  "captureCodeLocation",
  "extractLocationFromStack",
  "parseStackFrame",
  "startBrowserSpan",
  "recordErrorOnBrowserSpan",
  "recordErrorOnSpan",
  "tracedFetch",
  "recordClientError",
  "newError",
  "fromExternal",
  "globalThis.fetch",
  "global.fetch",
]);

export function toRepoRelativePath(rawFile: string | undefined | null): string {
  if (!rawFile) {
    return "";
  }
  let normalized = rawFile.replace(/\\/g, "/");
  normalized = normalized.replace(/^file:\/\//i, "");
  normalized = normalized.replace(/^webpack-internal:\/\/\/(?:\([^)]*\)\/)?/, "");
  normalized = normalized.replace(/^\.\//, "");

  const queryIdx = normalized.indexOf("?");
  if (queryIdx >= 0) {
    normalized = normalized.slice(0, queryIdx);
  }
  const hashIdx = normalized.indexOf("#");
  if (hashIdx >= 0) {
    normalized = normalized.slice(0, hashIdx);
  }

  const moduleIdx = normalized.lastIndexOf(REPO_MODULE_PREFIX);
  if (moduleIdx >= 0) {
    return normalized.slice(moduleIdx + REPO_MODULE_PREFIX.length);
  }

  const tsModulesIdx = normalized.lastIndexOf("typescript-modules/");
  if (tsModulesIdx >= 0) {
    return `typescript-modules/${normalized.slice(tsModulesIdx + "typescript-modules/".length)}`;
  }

  const srcIdx = normalized.lastIndexOf("/src/");
  if (srcIdx >= 0) {
    return normalized.slice(srcIdx + 1);
  }

  const appOriginIdx = normalized.indexOf("/_next/");
  if (appOriginIdx >= 0) {
    return normalized.slice(appOriginIdx + 1);
  }

  if (normalized.startsWith("http://") || normalized.startsWith("https://")) {
    const afterScheme = normalized.slice(normalized.indexOf("://") + 3);
    const slashIdx = afterScheme.indexOf("/");
    return slashIdx >= 0 ? afterScheme.slice(slashIdx + 1) : normalized;
  }

  const lastSlash = normalized.lastIndexOf("/");
  if (lastSlash >= 0 && (normalized.startsWith("/") || /^[A-Za-z]:\//.test(normalized))) {
    return normalized.slice(lastSlash + 1);
  }

  return normalized;
}

export interface ParsedFrame {
  functionName: string;
  filePath: string;
  lineNumber: number;
}

export function parseStackFrame(line: string): ParsedFrame | null {
  const v8WithFn = V8_FRAME_WITH_FN.exec(line);
  if (v8WithFn) {
    const fn = v8WithFn[1]?.trim() ?? "<anonymous>";
    const file = v8WithFn[2] ?? "";
    const lineNum = Number.parseInt(v8WithFn[3] ?? "0", 10);
    if (!Number.isFinite(lineNum) || lineNum <= 0) {
      return null;
    }
    return {
      functionName: fn,
      filePath: toRepoRelativePath(file),
      lineNumber: lineNum,
    };
  }

  const v8NoFn = V8_FRAME_NO_FN.exec(line);
  if (v8NoFn) {
    const file = v8NoFn[1] ?? "";
    const lineNum = Number.parseInt(v8NoFn[2] ?? "0", 10);
    if (!Number.isFinite(lineNum) || lineNum <= 0) {
      return null;
    }
    return {
      functionName: "<anonymous>",
      filePath: toRepoRelativePath(file),
      lineNumber: lineNum,
    };
  }

  const smFrame = SPIDERMONKEY_WEBKIT_FRAME.exec(line);
  if (smFrame) {
    const fn = smFrame[1]?.trim() || "<anonymous>";
    const file = smFrame[2] ?? "";
    const lineNum = Number.parseInt(smFrame[3] ?? "0", 10);
    if (!Number.isFinite(lineNum) || lineNum <= 0) {
      return null;
    }
    return {
      functionName: fn,
      filePath: toRepoRelativePath(file),
      lineNumber: lineNum,
    };
  }

  return null;
}

function isInternalInstrumentFrame(frame: ParsedFrame): boolean {
  if (INTERNAL_INSTRUMENT_FUNCTIONS.has(frame.functionName)) {
    return true;
  }
  if (!frame.filePath.includes(INSTRUMENT_PATH_MARKER)) {
    return false;
  }
  return !frame.filePath.endsWith(".test.ts") && !frame.filePath.endsWith(".test.tsx");
}

function isRuntimeNoiseFrame(frame: ParsedFrame): boolean {
  return (
    frame.filePath.startsWith("node:") ||
    frame.filePath.includes("node_modules/@opentelemetry/") ||
    frame.filePath.includes("node_modules/@vercel/otel/")
  );
}

/**
 * Parses a full stack trace string and picks the first caller frame after `skipFrames`,
 * skipping internal observability library frames (unless inside `*.test.ts`).
 */
export function extractLocationFromStack(
  stack: string | undefined | null,
  skipFrames = 0,
): CodeLocation | undefined {
  if (!stack) {
    return undefined;
  }
  const lines = stack.split("\n");
  const parsed: ParsedFrame[] = [];
  for (const line of lines) {
    const frame = parseStackFrame(line);
    if (frame) {
      parsed.push(frame);
    }
  }
  if (parsed.length === 0) {
    return undefined;
  }

  let skipped = 0;
  for (const frame of parsed) {
    if (isInternalInstrumentFrame(frame) || isRuntimeNoiseFrame(frame)) {
      continue;
    }
    if (skipped < skipFrames) {
      skipped++;
      continue;
    }
    return {
      function: frame.functionName,
      file: frame.filePath,
      line: frame.lineNumber,
    };
  }

  const fallback = parsed[Math.min(skipFrames, parsed.length - 1)];
  if (!fallback) {
    return undefined;
  }
  return {
    function: fallback.functionName,
    file: fallback.filePath,
    line: fallback.lineNumber,
  };
}

/**
 * Captures the caller's code location at call time using a fixed skip depth.
 */
export function captureCodeLocation(skipFrames = 0): CodeLocation | undefined {
  const err = new Error();
  return extractLocationFromStack(err.stack, skipFrames);
}

/**
 * Converts a `CodeLocation` into OpenTelemetry `code.*` span attributes.
 */
export function codeLocationAttributes(location: CodeLocation | undefined): TelemetryAttributes {
  if (!location) {
    return {};
  }
  const attrs: TelemetryAttributes = {};
  if (location.function) {
    attrs[ATTRS.CODE_FUNCTION_NAME] = location.function;
  }
  if (location.file) {
    attrs[ATTRS.CODE_FILE_PATH] = location.file;
  }
  if (typeof location.line === "number" && location.line > 0) {
    attrs[ATTRS.CODE_LINE_NUMBER] = location.line;
  }
  return attrs;
}

/**
 * Sanitizes a raw stack trace so every file path is repo-relative.
 */
export function sanitizeStackPaths(stack: string | undefined | null): string {
  if (!stack) {
    return "";
  }
  return stack
    .split("\n")
    .map((line) => {
      const v8WithFn = V8_FRAME_WITH_FN.exec(line);
      if (v8WithFn) {
        const fn = v8WithFn[1] ?? "<anonymous>";
        const file = toRepoRelativePath(v8WithFn[2]);
        const lineNum = v8WithFn[3] ?? "0";
        const colNum = v8WithFn[4] ?? "0";
        return `    at ${fn} (${file}:${lineNum}:${colNum})`;
      }
      const v8NoFn = V8_FRAME_NO_FN.exec(line);
      if (v8NoFn) {
        const file = toRepoRelativePath(v8NoFn[1]);
        const lineNum = v8NoFn[2] ?? "0";
        const colNum = v8NoFn[3] ?? "0";
        return `    at ${file}:${lineNum}:${colNum}`;
      }
      const sm = SPIDERMONKEY_WEBKIT_FRAME.exec(line);
      if (sm) {
        const fn = sm[1] ?? "";
        const file = toRepoRelativePath(sm[2]);
        const lineNum = sm[3] ?? "0";
        const colNum = sm[4] ?? "0";
        return `${fn}@${file}:${lineNum}:${colNum}`;
      }
      return line;
    })
    .join("\n");
}
