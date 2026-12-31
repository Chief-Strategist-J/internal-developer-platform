"use client";

import { useState } from "react";
import { Badge, Code, Group, Paper, Stack, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import {
  discoveryCanCancel,
  discoveryCanRetry,
  rotationKeyError,
  type Activity,
  type DiscoveryJob,
  type DiscoverySection,
  type Inventory,
  type SectionSummary
} from "../models/server-deployment.discovery.model";
import { statusColor } from "./status";
import { useOpsFeedback } from "./use-ops";

function SummaryBadges({ title, items }: Readonly<{ title: string; items: readonly SectionSummary[] }>) {
  if (items.length === 0) return <Text size="sm" c="dimmed">No {title.toLowerCase()} reported.</Text>;
  return (
    <Stack gap={UI_SPACE.sm}>
      <Text size="sm" fw={600}>{title}</Text>
      {items.map((item) => (
        <Group key={`${title}:${item.name}`} gap={UI_SPACE.sm} wrap="wrap">
          <Badge color={statusColor(item.state)}>{item.state}</Badge>
          <Text size="sm">{item.name}</Text>
          <Text size="xs" c="dimmed">{item.count} items{item.truncated ? " (partial)" : ""}</Text>
        </Group>
      ))}
    </Stack>
  );
}

/** Discovery jobs, inventory sections, runtimes, activity log, and SSH key rotation for one server. */
export function ServerDiscoveryPanel({
  ops,
  serverId,
  serverName,
  onRotated
}: Readonly<{
  ops: ServerDeploymentOpsAdapter;
  serverId: string;
  serverName: string;
  onRotated?: () => void;
}>) {
  const fb = useOpsFeedback();
  const [jobs, setJobs] = useState<readonly DiscoveryJob[]>([]);
  const [selectedJob, setSelectedJob] = useState<DiscoveryJob | null>(null);
  const [capabilities, setCapabilities] = useState<readonly SectionSummary[] | null>(null);
  const [permissions, setPermissions] = useState<readonly SectionSummary[] | null>(null);
  const [warnings, setWarnings] = useState<readonly SectionSummary[] | null>(null);
  const [jobAudit, setJobAudit] = useState<readonly Activity[]>([]);
  const [inventory, setInventory] = useState<Inventory | null>(null);
  const [runtimes, setRuntimes] = useState<readonly SectionSummary[] | null>(null);
  const [sectionName, setSectionName] = useState("");
  const [sectionData, setSectionData] = useState<DiscoverySection | null>(null);
  const [activity, setActivity] = useState<readonly Activity[]>([]);
  const [privateKey, setPrivateKey] = useState("");

  const keyErr = privateKey ? rotationKeyError(privateKey) : undefined;

  const loadJobs = () => fb.run("disc-list", async () => {
    const page = await ops.listDiscoveries(serverId);
    setJobs(page.items);
  });

  const inspectJob = (jobId: string) => fb.run("disc-detail", async () => {
    const job = await ops.getDiscovery(serverId, jobId);
    setSelectedJob(job);
    setCapabilities(null);
    setPermissions(null);
    setWarnings(null);
    setJobAudit([]);
  });

  return (
    <Disclosure label="Discovery, inventory & credentials">
      <Paper withBorder p={UI_SPACE.lg}>
        <Stack gap={UI_SPACE.sm}>
          {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
          {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}
          <Tabs defaultValue="discovery">
            <Tabs.List>
              <Tabs.Tab value="discovery">Discovery</Tabs.Tab>
              <Tabs.Tab value="inventory">Inventory &amp; runtimes</Tabs.Tab>
              <Tabs.Tab value="activity">Activity</Tabs.Tab>
              <Tabs.Tab value="credentials">Rotate SSH key</Tabs.Tab>
            </Tabs.List>

            <Tabs.Panel value="discovery" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" loading={fb.busy["disc-list"]} onClick={() => void loadJobs()}>Load discovery jobs</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["disc-val"]} onClick={() => void fb.run("disc-val", async () => {
                    const res = await ops.validateDiscovery(serverId);
                    return res;
                  }, "Discovery preconditions are valid.")}>Validate discovery</AppButton>
                  <AppButton compact loading={fb.busy["disc-start"]} onClick={() => void fb.run("disc-start", async () => {
                    const job = await ops.startDiscovery(serverId);
                    setSelectedJob(job);
                    await ops.listDiscoveries(serverId).then((p) => setJobs(p.items));
                  }, "Discovery started.")}>Start discovery</AppButton>
                </Group>
                {jobs.length === 0 && <Text size="sm" c="dimmed">No discovery jobs loaded.</Text>}
                {jobs.map((job) => (
                  <Group key={job.id} gap={UI_SPACE.sm} wrap="wrap">
                    <Badge color={statusColor(job.status)}>{job.status}</Badge>
                    <Code>{job.id}</Code>
                    <Text size="xs" c="dimmed">{new Date(job.createdAt).toLocaleString()}</Text>
                    <AppButton compact intent="subtle" loading={fb.busy["disc-detail"]} onClick={() => void inspectJob(job.id)}>Details</AppButton>
                    {discoveryCanRetry(job.status) && (
                      <>
                        <AppButton compact intent="secondary" loading={fb.busy[`rv:${job.id}`]} onClick={() => void fb.run(`rv:${job.id}`, () => ops.validateRetryDiscovery(serverId, job.id), "Retry is valid.")}>Validate retry</AppButton>
                        <AppButton compact intent="secondary" loading={fb.busy[`r:${job.id}`]} onClick={() => void fb.run(`r:${job.id}`, async () => {
                          const retried = await ops.retryDiscovery(serverId, job.id);
                          setSelectedJob(retried);
                          await ops.listDiscoveries(serverId).then((p) => setJobs(p.items));
                        }, "Discovery retry queued.")}>Retry</AppButton>
                      </>
                    )}
                    {discoveryCanCancel(job.status) && (
                      <>
                        <AppButton compact intent="secondary" loading={fb.busy[`cv:${job.id}`]} onClick={() => void fb.run(`cv:${job.id}`, () => ops.validateCancelDiscovery(serverId, job.id), "Cancel is valid.")}>Validate cancel</AppButton>
                        <AppButton compact intent="danger" loading={fb.busy[`c:${job.id}`]} confirmTitle="Cancel discovery" confirmLabel="Cancel job" confirmMessage={`Cancel running discovery job ${job.id} on ${serverName}?`} onClick={() => void fb.run(`c:${job.id}`, async () => {
                          const cancelled = await ops.cancelDiscovery(serverId, job.id);
                          setSelectedJob(cancelled);
                          await ops.listDiscoveries(serverId).then((p) => setJobs(p.items));
                        }, "Discovery cancelled.")}>Cancel</AppButton>
                      </>
                    )}
                  </Group>
                ))}
                {selectedJob && (
                  <Paper withBorder p={UI_SPACE.sm}>
                    <Stack gap={UI_SPACE.sm}>
                      <Group gap={UI_SPACE.sm} wrap="wrap">
                        <Text size="sm" fw={600}>Job</Text>
                        <Code>{selectedJob.id}</Code>
                        <Badge color={statusColor(selectedJob.status)}>{selectedJob.status}</Badge>
                      </Group>
                      {selectedJob.failure && <NoticeAlert notice={{ ok: false, text: selectedJob.failure }} />}
                      <Group gap={UI_SPACE.sm} wrap="wrap">
                        <AppButton compact intent="secondary" loading={fb.busy["cap"]} onClick={() => void fb.run("cap", async () => setCapabilities(await ops.getDiscoveryCapabilities(serverId, selectedJob.id)))}>Capabilities</AppButton>
                        <AppButton compact intent="secondary" loading={fb.busy["perm"]} onClick={() => void fb.run("perm", async () => setPermissions(await ops.getDiscoveryPermissions(serverId, selectedJob.id)))}>Permissions</AppButton>
                        <AppButton compact intent="secondary" loading={fb.busy["warn"]} onClick={() => void fb.run("warn", async () => setWarnings(await ops.getDiscoveryWarnings(serverId, selectedJob.id)))}>Warnings</AppButton>
                        <AppButton compact intent="secondary" loading={fb.busy["daudit"]} onClick={() => void fb.run("daudit", async () => setJobAudit((await ops.getDiscoveryAudit(serverId, selectedJob.id)).items))}>Audit trail</AppButton>
                      </Group>
                      {capabilities && <SummaryBadges title="Capabilities" items={capabilities} />}
                      {permissions && <SummaryBadges title="Permissions" items={permissions} />}
                      {warnings && <SummaryBadges title="Warnings" items={warnings} />}
                      {jobAudit.length > 0 && (
                        <Stack gap={4}>
                          <Text size="sm" fw={600}>Job audit</Text>
                          {jobAudit.map((ev) => (
                            <Group key={ev.id} gap={UI_SPACE.sm} wrap="wrap">
                              <Badge color={THEME_STATUS_COLOR.neutral}>{ev.type}</Badge>
                              <Text size="xs" c="dimmed">{ev.actorId} · {new Date(ev.occurredAt).toLocaleString()}</Text>
                            </Group>
                          ))}
                        </Stack>
                      )}
                    </Stack>
                  </Paper>
                )}
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="inventory" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" loading={fb.busy["inv"]} onClick={() => void fb.run("inv", async () => setInventory(await ops.getInventory(serverId)))}>Load inventory</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["rt"]} onClick={() => void fb.run("rt", async () => setRuntimes(await ops.getRuntimes(serverId)))}>Load runtimes</AppButton>
                </Group>
                {inventory && (
                  <Stack gap={UI_SPACE.sm}>
                    <Text size="xs" c="dimmed">Job {inventory.jobId} · discovered {new Date(inventory.discoveredAt).toLocaleString()}</Text>
                    <SummaryBadges title="Inventory sections" items={inventory.sections} />
                  </Stack>
                )}
                {runtimes && <SummaryBadges title="Runtimes" items={runtimes} />}
                <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
                  <AppTextInput label="Inspect section" placeholder="containers" value={sectionName} onChange={(e) => setSectionName(e.currentTarget.value)} />
                  <AppButton compact intent="secondary" disabled={!sectionName.trim()} loading={fb.busy["sec"]} onClick={() => void fb.run("sec", async () => setSectionData(await ops.getInventorySection(serverId, sectionName.trim())))}>Load section</AppButton>
                </Group>
                {sectionData && (
                  <Stack gap={4}>
                    <Group gap={UI_SPACE.sm}>
                      <Text size="sm" fw={600}>{sectionData.name}</Text>
                      <Badge color={statusColor(sectionData.state)}>{sectionData.state}</Badge>
                      {sectionData.truncated && <Text size="xs" c="dimmed">Truncated</Text>}
                    </Group>
                    <Code block>{JSON.stringify(sectionData.items, null, 2)}</Code>
                  </Stack>
                )}
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="activity" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm}>
                  <AppButton compact intent="secondary" loading={fb.busy["act"]} onClick={() => void fb.run("act", async () => setActivity((await ops.listServerActivity(serverId)).items))}>Load activity</AppButton>
                </Group>
                {activity.length === 0 && <Text size="sm" c="dimmed">No activity loaded.</Text>}
                {activity.map((ev) => (
                  <Group key={ev.id} gap={UI_SPACE.sm} wrap="wrap">
                    <Badge color={THEME_STATUS_COLOR.neutral}>{ev.type}</Badge>
                    <Text size="xs" c="dimmed">{ev.actorId} · {new Date(ev.occurredAt).toLocaleString()}</Text>
                  </Group>
                ))}
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="credentials" pt={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <AppSecretInput
                  label="New SSH private key"
                  required
                  autoComplete="off"
                  description="Write-only secret. Never echoed back after submission."
                  value={privateKey}
                  error={keyErr}
                  onChange={(e) => setPrivateKey(e.currentTarget.value)}
                />
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" disabled={!privateKey || Boolean(keyErr)} loading={fb.busy["rot-val"]} onClick={() => void fb.run("rot-val", () => ops.validateRotateCredentials(serverId, { privateKey }), "New private key passed validation.")}>Validate key</AppButton>
                  <AppButton
                    compact
                    intent="danger"
                    disabled={!privateKey || Boolean(keyErr)}
                    loading={fb.busy["rot"]}
                    confirmTitle="Rotate SSH credentials"
                    confirmLabel="Rotate key"
                    confirmMessage={`Replace the stored SSH private key for ${serverName}? Existing key will no longer be used.`}
                    onClick={() => void fb.run("rot", async () => {
                      const nextKey = privateKey;
                      setPrivateKey("");
                      await ops.rotateCredentials(serverId, { privateKey: nextKey });
                      onRotated?.();
                    }, "SSH private key rotated.")}
                  >
                    Rotate key
                  </AppButton>
                </Group>
              </Stack>
            </Tabs.Panel>
          </Tabs>
        </Stack>
      </Paper>
    </Disclosure>
  );
}
