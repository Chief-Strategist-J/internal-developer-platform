/**
 * Blueprint: one row per source id with its saved state and a form for base URL and token.
 * Invariants: the token field is write-only; delete asks for confirmation.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Card, Group, Stack, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { UI_SPACE } from "../../../shared/theme/theme";
import type { ProblemDetails } from "../../../shared/errors/problem";
import { deleteConnection, listConnections, problemOf, saveConnection } from "../adapter/monitoring.adapter";
import { MONITORING_SOURCES, type Connection } from "../models/monitoring.model";
import { TableSkeleton } from "../../../shared/ui/shimmer";

type Props = Readonly<{ token: string; baseUrl: string }>;

function Row({ source, saved, token, baseUrl, onChanged }: Props & Readonly<{ source: string; saved: Connection | undefined; onChanged: () => Promise<void> }>) {
  const [address, setAddress] = useState<string | null>(null);
  const [secret, setSecret] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ProblemDetails>();
  const value = address ?? saved?.baseUrl ?? "";

  const run = async (change: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try {
      await change();
      setAddress(null);
      setSecret("");
      await onChanged();
    } catch (e) {
      setError(problemOf(e));
      await onChanged();
    }
    setBusy(false);
  };

  return (
    <Card withBorder>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between">
          <Group gap={UI_SPACE.sm}>
            <Text fw={600}>{source}</Text>
            <Badge variant="dot" color={saved ? "green" : "gray"}>{saved ? "Saved" : "Not configured"}</Badge>
            {saved?.hasToken && <Badge variant="light">Token saved</Badge>}
          </Group>
          {saved && <Text size="xs" c="dimmed">{saved.baseUrl} · {new Date(saved.updatedAt).toLocaleString()}</Text>}
        </Group>
        <Disclosure label={saved ? "Edit connection" : "Add connection"}>
          <form onSubmit={(e) => { e.preventDefault(); void run(() => saveConnection(baseUrl, token, source, value.trim(), secret, saved?.version)); }}>
            <Stack gap={UI_SPACE.sm}>
              <AppTextInput label="Base URL" type="url" required value={value} onChange={(e) => setAddress(e.currentTarget.value)} />
              <AppSecretInput label="Token" autoComplete="off" hint={saved?.hasToken ? "A token is saved and is never shown. Enter a new one to replace it." : "Leave empty if the source needs none."} value={secret} onChange={(e) => setSecret(e.currentTarget.value)} />
              {error && <ProblemAlert problem={error} />}
              <Group gap={UI_SPACE.sm}>
                <AppButton compact type="submit" loading={busy}>Save</AppButton>
                {saved && (
                  <AppButton compact intent="danger" disabled={busy} confirmTitle={`Delete ${source} connection`} confirmLabel="Delete"
                    confirmMessage={`The saved address and token for ${source} are removed. Its operations stop working until you add it again.`}
                    onClick={() => void run(() => deleteConnection(baseUrl, token, source, saved.version))}>Delete</AppButton>
                )}
              </Group>
            </Stack>
          </form>
        </Disclosure>
      </Stack>
    </Card>
  );
}

export function ConnectionsView({ token, baseUrl }: Props) {
  const [saved, setSaved] = useState<Connection[]>();
  const [error, setError] = useState<ProblemDetails>();

  const load = useCallback(async () => {
    try {
      setSaved(await listConnections(baseUrl, token));
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);
  useEffect(() => { void load(); }, [load]);

  if (error) return <ProblemAlert problem={error} actions={<AppButton compact intent="secondary" onClick={() => void load()}>Retry</AppButton>} />;
  if (!saved) return <TableSkeleton rows={3} columns={3} />;
  return (
    <Stack gap={UI_SPACE.sm}>
      {MONITORING_SOURCES.map((source) => (
        <Row key={source} source={source} saved={saved.find((c) => c.source === source)} token={token} baseUrl={baseUrl} onChanged={load} />
      ))}
    </Stack>
  );
}
