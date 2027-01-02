/**
 * Shared semantic Alert components for API problem responses and operation notices.
 * Enforces semantic severity colors on error code badges and subdued 11px monospace
 * trace metadata without stark inline code pill boxes inside colored alerts.
 */
"use client";

import React from "react";
import { Alert, Badge, CopyButton, Group, Stack, Text, Tooltip } from "@mantine/core";
import { IconAlertTriangle, IconCheck, IconCopy } from "@tabler/icons-react";
import { CARD_TEXT } from "../constants/overview.constants";
import { canRetry, explainProblem, formatProblemCode, parseErrorMessage, type ProblemDetails } from "../errors/problem";
import { AppActionIcon, AppButton } from "./action-button";

export type AlertSeverity = "error" | "warning" | "success" | "info";

const SEVERITY_COLOR: Readonly<Record<AlertSeverity, string>> = {
  error: "red",
  warning: "orange",
  success: "green",
  info: "olive"
};

export interface NoticeLike {
  readonly ok: boolean;
  readonly text: string;
  readonly code?: string;
  readonly status?: number;
  readonly traceId?: string;
  readonly requestId?: string;
  readonly correlationId?: string;
  readonly severity?: AlertSeverity;
}

export function ProblemCodeBadge({
  code,
  severity = "error"
}: Readonly<{
  code: string;
  severity?: AlertSeverity;
}>) {
  const label = formatProblemCode(code);
  if (!label) return null;
  return (
    <Badge
      size="xs"
      variant="light"
      color={SEVERITY_COLOR[severity]}
      title={code}
      data-problem-code={code}
    >
      {label}
    </Badge>
  );
}

export function TraceMeta({
  status,
  code,
  traceId,
  requestId,
  correlationId,
  severity = "error",
  extraBadges
}: Readonly<{
  status?: number;
  code?: string;
  traceId?: string;
  requestId?: string;
  correlationId?: string;
  severity?: AlertSeverity;
  extraBadges?: React.ReactNode;
}>) {
  const hasAny =
    Boolean(code) ||
    Boolean(extraBadges) ||
    status !== undefined ||
    Boolean(traceId) ||
    Boolean(requestId) ||
    Boolean(correlationId);
  if (!hasAny) return null;

  return (
    <Group gap={8} wrap="wrap" align="center">
      {code && <ProblemCodeBadge code={code} severity={severity} />}
      {extraBadges}
      {status !== undefined && (
        <Text span size="xs" ff="monospace" c="dimmed" className="tabular-nums">
          HTTP {status}
        </Text>
      )}
      {traceId && (
        <Group gap={4} wrap="nowrap" align="center">
          <Text
            span
            size="xs"
            ff="monospace"
            c="dimmed"
            className="tabular-nums"
            style={{ overflowWrap: "anywhere" }}
          >
            Trace: {traceId}
          </Text>
          <CopyButton value={traceId}>
            {({ copied, copy }) => (
              <Tooltip label={copied ? "Copied trace ID" : "Copy trace ID"} withArrow>
                <AppActionIcon
                  compact
                  size="xs"
                  variant="subtle"
                  color="gray"
                  aria-label={copied ? "Copied trace ID" : "Copy trace ID"}
                  onClick={copy}
                >
                  {copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
                </AppActionIcon>
              </Tooltip>
            )}
          </CopyButton>
        </Group>
      )}
      {requestId && (
        <Text
          span
          size="xs"
          ff="monospace"
          c="dimmed"
          className="tabular-nums"
          style={{ overflowWrap: "anywhere" }}
        >
          Request: {requestId}
        </Text>
      )}
      {correlationId && (
        <Text
          span
          size="xs"
          ff="monospace"
          c="dimmed"
          className="tabular-nums"
          style={{ overflowWrap: "anywhere" }}
        >
          Correlation: {correlationId}
        </Text>
      )}
    </Group>
  );
}

export function ProblemAlert({
  problem,
  severity = "error",
  p = 16,
  onClose,
  actions,
  extraBadges,
  onRetry,
  retryLabel
}: Readonly<{
  onRetry?: (() => void) | undefined;
  retryLabel?: string | undefined;
  problem: ProblemDetails;
  severity?: AlertSeverity;
  p?: number;
  onClose?: () => void;
  actions?: React.ReactNode;
  extraBadges?: React.ReactNode;
}>) {
  const isAlert = severity === "error" || severity === "warning";
  // A message made by an adapter may carry "(HTTP 409 · Code: … · Trace: …)".
  const parsed = parseErrorMessage(problem.detail);
  const full: ProblemDetails = { ...parsed, ...problem, detail: parsed.message };
  const shown = explainProblem(full);
  return (
    <Alert
      p={p}
      color={SEVERITY_COLOR[severity]}
      title={isAlert ? shown.title : problem.title}
      role={isAlert ? "alert" : "status"}
      withCloseButton={Boolean(onClose)}
      onClose={onClose}
      icon={isAlert ? <IconAlertTriangle size={16} aria-hidden="true" /> : undefined}
    >
      <Stack gap={8}>
        <Group justify="space-between" align="flex-start" wrap="wrap" gap={8}>
          <Text size="sm" fw={500} style={{ flex: 1 }}>
            {shown.detail}
          </Text>
          {actions}
          {onRetry && canRetry(full) && (
            <AppButton compact intent="secondary" aria-label={retryLabel} onClick={onRetry}>{CARD_TEXT.retry}</AppButton>
          )}
        </Group>
        {isAlert && shown.todo && <Text size="sm">What to do: {shown.todo}</Text>}
        <TraceMeta
          status={full.status}
          code={full.code}
          traceId={full.traceId}
          requestId={full.requestId}
          severity={severity}
          extraBadges={extraBadges}
        />
      </Stack>
    </Alert>
  );
}

export function NoticeAlert({
  notice,
  p = 16,
  onClose,
  actions,
  extraBadges,
  role
}: Readonly<{
  notice: NoticeLike;
  p?: number;
  onClose?: () => void;
  actions?: React.ReactNode;
  extraBadges?: React.ReactNode;
  role?: "alert" | "status";
}>) {
  const parsed = parseErrorMessage(notice.text);
  const code = notice.code || parsed.code;
  const traceId = notice.traceId || parsed.traceId;
  const status = notice.status ?? parsed.status;
  const requestId = notice.requestId || parsed.requestId;
  const correlationId = notice.correlationId;
  const severity: AlertSeverity =
    notice.severity ?? (notice.ok ? "success" : code === "SCI_KILL_SWITCH" ? "warning" : "error");
  const isAlert = severity === "error" || severity === "warning";
  const shown = isAlert
    ? explainProblem({ detail: parsed.message, ...(status === undefined ? {} : { status }), ...(code ? { code } : {}) })
    : { detail: parsed.message, todo: undefined };
  const hasMeta =
    Boolean(code) ||
    Boolean(extraBadges) ||
    status !== undefined ||
    Boolean(traceId) ||
    Boolean(requestId) ||
    Boolean(correlationId);

  return (
    <Alert
      p={p}
      role={role ?? (isAlert ? "alert" : "status")}
      color={SEVERITY_COLOR[severity]}
      withCloseButton={Boolean(onClose)}
      onClose={onClose}
      icon={isAlert ? <IconAlertTriangle size={16} aria-hidden="true" /> : undefined}
    >
      <Group justify="space-between" align="flex-start" wrap="wrap" gap={8}>
        <Stack gap={8} style={{ flex: 1, minWidth: 0 }}>
          <Text size="sm" fw={hasMeta ? 500 : 400}>
            {shown.detail}
          </Text>
          {shown.todo && <Text size="sm">What to do: {shown.todo}</Text>}
          {hasMeta && (
            <TraceMeta
              status={status}
              code={code}
              traceId={traceId}
              requestId={requestId}
              correlationId={correlationId}
              severity={severity}
              extraBadges={extraBadges}
            />
          )}
        </Stack>
        {actions}
      </Group>
    </Alert>
  );
}

/** Says what is missing and offers the action that already creates or connects it. */
export function EmptyState({ message, action }: Readonly<{ message: string; action?: { label: string; onClick: () => void } }>) {
  return (
    <Stack gap={8} align="flex-start" role="status">
      <Text size="sm" c="dimmed">{message}</Text>
      {action && <AppButton compact intent="secondary" className="watch-button" onClick={action.onClick}>{action.label}</AppButton>}
    </Stack>
  );
}

/** A failed read or write: title, detail, trace ID, and Retry only when sending again can work. */
export function ErrorState({ problem, onRetry, retryLabel }: Readonly<{ problem: ProblemDetails; onRetry?: () => void; retryLabel?: string }>) {
  return <ProblemAlert problem={problem} onRetry={onRetry} retryLabel={retryLabel} />;
}
