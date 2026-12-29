"use client";

import { useState } from "react";
import { Anchor, CopyButton, Group, Popover, Stack, Text } from "@mantine/core";
import { IconEye, IconEyeOff, IconTools } from "@tabler/icons-react";
import { AppActionIcon, AppButton } from "./action-button";
import { DetailBlockSkeleton } from "./shimmer";

interface DevTool { name: string; url: string; username: string; password: string; note: string }
type Load = { state: "idle" | "loading" | "unavailable" } | { state: "ready"; tools: DevTool[] };

function Secret({ value }: { value: string }) {
  const [shown, setShown] = useState(false);
  return (
    <Group gap={8} wrap="nowrap" miw={0} style={{ flex: 1 }}>
      <Text size="sm" ff="monospace" miw={0} style={{ flex: 1, overflowWrap: "anywhere" }}>{shown ? value : "•".repeat(Math.min(value.length, 12))}</Text>
      <AppActionIcon compact variant="subtle" color="gray" style={{ flexShrink: 0 }} aria-label={shown ? "Hide password" : "Show password"} onClick={() => setShown(!shown)}>{shown ? <IconEyeOff size={14} aria-hidden="true" /> : <IconEye size={14} aria-hidden="true" />}</AppActionIcon>
      <CopyButton value={value}>{({ copied, copy }) => <AppButton compact intent="ghost" style={{ flexShrink: 0 }} onClick={copy}>{copied ? "Copied" : "Copy"}</AppButton>}</CopyButton>
    </Group>
  );
}

function Row({ label, value, secret }: { label: string; value: string; secret?: boolean }) {
  return (
    <Group gap={8} wrap="nowrap" align="flex-start">
      <Text size="sm" c="dimmed" w={72} style={{ flexShrink: 0 }}>{label}</Text>
      {secret ? <Secret value={value} /> : (
        <Group gap={8} wrap="nowrap" miw={0} style={{ flex: 1 }}>
          <Text size="sm" ff="monospace" miw={0} style={{ flex: 1, overflowWrap: "anywhere" }}>{value}</Text>
          <CopyButton value={value}>{({ copied, copy }) => <AppButton compact intent="ghost" style={{ flexShrink: 0 }} onClick={copy}>{copied ? "Copied" : "Copy"}</AppButton>}</CopyButton>
        </Group>
      )}
    </Group>
  );
}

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
    <Popover width="min(360px, calc(100vw - 24px))" position="bottom-end" shadow="none" onChange={(opened) => void open(opened)}>
      <Popover.Target><AppButton compact intent="secondary" leftSection={<IconTools size={14} />}>Dev tools</AppButton></Popover.Target>
      <Popover.Dropdown p={16}>
        {load.state === "loading" && <DetailBlockSkeleton lines={3} />}
        {load.state === "unavailable" && <Text size="sm" c="dimmed">Tool logins are only shown by the local dev portal (scripts/run/portal-dev.sh).</Text>}
        {load.state === "ready" && (
          <Stack gap={16}>
            {load.tools.map((t) => (
              <Stack key={t.name} gap={8}>
                <Anchor size="sm" fw={500} href={t.url} target="_blank" rel="noreferrer">{t.name}</Anchor>
                <Row label="URL" value={t.url} />
                {t.username ? <Row label="Username" value={t.username} /> : null}
                {t.password ? <Row label="Password" value={t.password} secret /> : null}
                {t.note ? <Text size="sm" c="dimmed">{t.note}</Text> : null}
              </Stack>
            ))}
          </Stack>
        )}
      </Popover.Dropdown>
    </Popover>
  );
}
