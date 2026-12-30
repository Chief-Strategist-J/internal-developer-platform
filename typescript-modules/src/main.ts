/**
 * Role: Standalone Node.js HTTP entrypoint serving public and admin health endpoints.
 * Blueprint: IF-02 / OB-03 / OB-60 (registers server telemetry, wraps requests in `withServerRequestSpan`, logs JSON via `log`).
 * Invariants: Zero raw `process.stdout.write` calls; zero fake/hardcoded trace IDs; stamps real trace headers on responses.
 */

import http, { IncomingMessage, ServerResponse } from "http";
import { buildHealthChecksModule } from "./features/health-checks/index.js";
import {
  activeTraceId,
  fromExternal,
  injectHeaders,
  log,
  registerServerTelemetry,
  withServerRequestSpan,
} from "./infra/observability/instrument/server.js";
import { SYSTEM_CONSTANTS } from "./shared/constants/system.constants.js";

registerServerTelemetry();

const healthModule = buildHealthChecksModule();

function writeJsonResponse(res: ServerResponse, statusCode: number, body: Record<string, unknown>): void {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  injectHeaders(headers);
  res.writeHead(statusCode, headers);
  res.end(JSON.stringify(body));
}

function handleUnhandledError(res: ServerResponse, serverName: string, err: unknown): void {
  const wrapped = fromExternal(err, "internal", "http request handler failed");
  log("ERROR", "http_request_handler_failed", {
    server: serverName,
    error_type: wrapped.errorKind,
    error_fingerprint: wrapped.fingerprint,
  });
  if (!res.headersSent) {
    writeJsonResponse(res, 500, {
      success: false,
      statusCode: 500,
      data: null,
      error: { code: "INTERNAL_ERROR", message: "Internal server error" },
      meta: { timestamp: new Date().toISOString(), traceId: activeTraceId() ?? null },
    });
  }
}

const adminServer = http.createServer((req: IncomingMessage, res: ServerResponse) => {
  void withServerRequestSpan(
    { method: req.method ?? "GET", path: req.url ?? "/", headers: req.headers },
    async () => {
      try {
        const handled = await healthModule.handle(req, res);
        if (!handled) {
          writeJsonResponse(res, 404, {
            success: false,
            statusCode: 404,
            data: null,
            error: { code: "NOT_FOUND", message: "Resource not found on admin server" },
            meta: { timestamp: new Date().toISOString(), traceId: activeTraceId() ?? null },
          });
        }
      } catch (err) {
        handleUnhandledError(res, "admin", err);
      }
    },
  );
});

const publicServer = http.createServer((req: IncomingMessage, res: ServerResponse) => {
  void withServerRequestSpan(
    { method: req.method ?? "GET", path: req.url ?? "/", headers: req.headers },
    async () => {
      try {
        const handled = await healthModule.handle(req, res);
        if (!handled) {
          writeJsonResponse(res, 200, {
            success: true,
            statusCode: 200,
            data: {
              service: SYSTEM_CONSTANTS.SERVICE_NAME,
              status: "RUNNING",
            },
            error: null,
            meta: {
              timestamp: new Date().toISOString(),
              traceId: activeTraceId() ?? null,
            },
          });
        }
      } catch (err) {
        handleUnhandledError(res, "public", err);
      }
    },
  );
});

const port = Number(process.env["PORT"]) || SYSTEM_CONSTANTS.DEFAULT_PORT;
const adminPort = Number(process.env["ADMIN_PORT"]) || SYSTEM_CONSTANTS.DEFAULT_ADMIN_PORT;

adminServer.listen(adminPort, SYSTEM_CONSTANTS.DEFAULT_ADMIN_HOST, () => {
  log("INFO", "admin_server_listening", {
    host: SYSTEM_CONSTANTS.DEFAULT_ADMIN_HOST,
    port: adminPort,
  });
});

publicServer.listen(port, SYSTEM_CONSTANTS.DEFAULT_HOST, () => {
  log("INFO", "public_server_listening", {
    host: SYSTEM_CONSTANTS.DEFAULT_HOST,
    port,
  });
});

const shutdown = (signal: string) => {
  log("INFO", "server_shutdown_started", { signal });
  adminServer.close(() => {
    publicServer.close(() => {
      process.exit(0);
    });
  });
  setTimeout(() => {
    process.exit(1);
  }, SYSTEM_CONSTANTS.SERVER_DRAIN_TIMEOUT_MS);
};

process.on("SIGTERM", () => shutdown("SIGTERM"));
process.on("SIGINT", () => shutdown("SIGINT"));
