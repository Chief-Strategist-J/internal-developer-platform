"use client";

import React, { useState } from "react";
import { Anchor, Button, CopyButton, Group, Loader, Popover, Stack, Text } from "@mantine/core";
import { IconEye, IconEyeOff, IconTools } from "@tabler/icons-react";

interface DevTool { name: string; url: string; username: string; password: string; note: string }
type Load = { state: "idle" | "loading" | "unavailable" } | { state: "ready"; tools: DevTool[] };

function Secret({ value }: { value: string }) {
  const [shown, setShown] = useState(false);
  return (
    <Group gap={4} wrap="nowrap">
      <Text size="xs" ff="monospace">{shown ? value : "•".repeat(Math.min(value.length, 12))}</Text>
      <Button size="compact-xs" variant="subtle" aria-label={shown ? "Hide password" : "Show password"} onClick={() => setShown(!shown)}>{shown ? <IconEyeOff size={14} /> : <IconEye size={14} />}</Button>
      <CopyButton value={value}>{({ copied, copy }) => <Button size="compact-xs" variant="subtle" onClick={copy}>{copied ? "Copied" : "Copy"}</Button>}</CopyButton>
    </Group>
  );
}

function Row({ label, value, secret }: { label: string; value: string; secret?: boolean }) {
  return (
    <Group gap="xs" wrap="nowrap" align="flex-start">
      <Text size="xs" c="dimmed" w={64} style={{ flexShrink: 0 }}>{label}</Text>
      {secret ? <Secret value={value} /> : (
        <Group gap={4} wrap="nowrap" miw={0} style={{ flex: 1 }}>
          <Text size="xs" ff="monospace" miw={0} style={{ flex: 1, overflowWrap: "anywhere" }}>{value}</Text>
          <CopyButton value={value}>{({ copied, copy }) => <Button size="compact-xs" variant="subtle" style={{ flexShrink: 0 }} onClick={copy}>{copied ? "Copied" : "Copy"}</Button>}</CopyButton>
        </Group>
      )}
    </Group>
  );
}

// Fetches from the portal's own server route; it answers 404 outside local development, so nothing is shown there.
export function DevTools() {
  const [load, setLoad] = useState<Load>({ state: "idle" });
  const open = async (opened: boolean) => {
    if (!opened || load.state === "loading") return;
    setLoad({ state: "loading" });
    try {
      const res = await fetch("/dev-tools", { cache: "no-store" });
      setLoad(res.ok ? { state: "ready", tools: ((await res.json()) as { tools: DevTool[] }).tools } : { state: "unavailable" });
    } catch {
      setLoad({ state: "unavailable" });
    }
  };
  return (
    <Popover width={360} position="bottom-end" shadow="md" onChange={(opened) => void open(opened)}>
      <Popover.Target><Button variant="default" size="xs" leftSection={<IconTools size={14} />}>Dev tools</Button></Popover.Target>
      <Popover.Dropdown>
        {load.state === "loading" && <Loader size="xs" />}
        {load.state === "unavailable" && <Text size="xs" c="dimmed">Tool logins are only shown by the local dev portal (scripts/run/portal-dev.sh).</Text>}
        {load.state === "ready" && (
          <Stack gap="sm">
            {load.tools.map((t) => (
              <Stack key={t.name} gap={2}>
                <Anchor size="sm" fw={600} href={t.url} target="_blank" rel="noreferrer">{t.name}</Anchor>
                <Row label="URL" value={t.url} />
                {t.username ? <Row label="Username" value={t.username} /> : null}
                {t.password ? <Row label="Password" value={t.password} secret /> : null}
                {t.note ? <Text size="xs" c="dimmed">{t.note}</Text> : null}
              </Stack>
            ))}
          </Stack>
        )}
      </Popover.Dropdown>
    </Popover>
  );
}
