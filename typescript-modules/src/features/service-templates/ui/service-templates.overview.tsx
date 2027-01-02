/**
 * Blueprint: service templates overview: template versions, their lineage, and the commands the API allows.
 * Publishing a version stays with CI: it needs a signed tag and gate evidence no person types in.
 */
"use client";

import { useCallback, useState } from "react";
import { Group, Modal, Stack, Text } from "@mantine/core";
import { IconAdjustments, IconGitFork, IconTemplate, IconToggleRight } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { EmptyState, ProblemAlert } from "../../../shared/ui/problem-alert";
import { CardButton, Hero, OverviewGrid, Pill, Segments, ShortList, useCardLoad, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { listLineage, listTemplates, templateCommand, type TemplateStatus, type TemplateVersion } from "../adapter/service-templates.adapter";
import { getTemplatePolicy } from "../adapter/template-policy.adapter";
import { TemplatePolicyDialog } from "./template-policy.form";

const STATUS: Record<TemplateStatus, Tone> = { ACTIVE: "green", DRAFT: "blue", DEPRECATED: "yellow", YANKED: "red" };

type Command = "instantiate" | "lifecycle" | "upgrade-fleet";

interface Field { readonly name: string; readonly label: string; readonly options?: readonly string[]; readonly optional?: boolean }

const COMMANDS: Record<Command, { title: string; from: readonly TemplateStatus[]; fields: readonly Field[] }> = {
  instantiate: {
    title: "Create a service from a template",
    from: ["ACTIVE"],
    fields: [
      { name: "serviceName", label: "Service name" }, { name: "namespace", label: "Namespace" }, { name: "ownerGroup", label: "Owner group" },
      { name: "costCenter", label: "Cost center" }, { name: "environment", label: "Environment" }, { name: "imageRef", label: "Image reference" },
      { name: "incidentTier", label: "Incident tier", optional: true }, { name: "onCallPager", label: "On-call pager", optional: true },
      { name: "runbookUrl", label: "Runbook URL", optional: true }, { name: "answers", label: "Template answers (key=value, comma separated)", optional: true }
    ]
  },
  lifecycle: {
    title: "Change a template version's status",
    from: ["DRAFT", "ACTIVE", "DEPRECATED"],
    fields: [{ name: "targetStatus", label: "New status", options: ["ACTIVE", "DEPRECATED", "YANKED"] }, { name: "reason", label: "Reason", optional: true }]
  },
  "upgrade-fleet": {
    title: "Upgrade services to a template version",
    from: ["ACTIVE"],
    fields: [{ name: "class", label: "Upgrade class", options: ["ROUTINE", "SECURITY", "POLICY_DRIVEN"] }, { name: "cveId", label: "CVE ID", optional: true }]
  }
};

export const parseAnswers = (text: string) =>
  text.split(",").map((pair) => pair.trim()).filter(Boolean).map((pair) => {
    const [key = "", ...rest] = pair.split("=");
    return { key: key.trim(), value: rest.join("=").trim() };
  });

function CommandDialog({ command, templates, token, baseUrl, onClose, onDone }: Readonly<{ command: Command; templates: readonly TemplateVersion[]; token: string; baseUrl: string; onClose: () => void; onDone: () => void }>) {
  const spec = COMMANDS[command];
  const [id, setId] = useState("");
  const [values, setValues] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const choices = templates.filter((t) => spec.from.includes(t.status));
  const picked = choices.find((t) => t.id === id);
  const missing = !picked || spec.fields.some((f) => !f.optional && !values[f.name]?.trim());
  const send = async () => {
    if (!picked) return;
    setBusy(true);
    setFailed("");
    const filled: Record<string, unknown> = Object.fromEntries(Object.entries(values).map(([k, v]) => [k, v.trim()]).filter(([, v]) => v));
    if (command === "instantiate") filled["answers"] = parseAnswers(values["answers"] ?? "");
    if (command === "lifecycle") filled["version"] = picked.version;
    try {
      await templateCommand(baseUrl, token, picked.id, command, filled, command === "lifecycle" ? picked.version : undefined);
      onDone();
      onClose();
    } catch (e) {
      setFailed(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  };
  return (
    <Modal opened onClose={onClose} title={spec.title}>
      <form onSubmit={(e) => { e.preventDefault(); void send(); }}>
        <Stack gap={8}>
          {choices.length === 0 && <Text size="sm" c="dimmed">No template version is in a status that allows this.</Text>}
          <AppSelect label="Template version" required data={choices.map((t) => ({ value: t.id, label: `${t.name} ${t.semver} · ${t.status}` }))} value={id || null} onChange={(v) => setId(v ?? "")} />
          {spec.fields.map((f) => f.options ? (
            <AppSelect key={f.name} label={f.label} required={!f.optional} data={[...f.options]} value={values[f.name] ?? null} onChange={(v) => setValues({ ...values, [f.name]: v ?? "" })} />
          ) : (
            <AppTextInput key={f.name} label={f.label} required={!f.optional} value={values[f.name] ?? ""} onChange={(e) => setValues({ ...values, [f.name]: e.currentTarget.value })} />
          ))}
          {failed && <ProblemAlert problem={{ detail: failed }} />}
          <Group justify="flex-end">
            <AppButton compact type="submit" loading={busy} disabled={missing}>Submit</AppButton>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
}

export function ServiceTemplatesOverview({ token, baseUrl }: Readonly<{ token: string; baseUrl: string }>) {
  const templates = useCardLoad(["service-templates.overview:1", baseUrl, token].join("|"), useCallback(() => listTemplates(baseUrl, token), [baseUrl, token]));
  const lineage = useCardLoad(["service-templates.overview:2", baseUrl, token].join("|"), useCallback(() => listLineage(baseUrl, token), [baseUrl, token]));
  const policy = useCardLoad(["service-templates.overview:3", baseUrl, token].join("|"), useCallback(() => getTemplatePolicy(baseUrl, token), [baseUrl, token]));
  const [editing, setEditing] = useState(false);
  const [command, setCommand] = useState<Command>();
  // Instantiate, lifecycle and fleet upgrade run on the server after it answers, so only acceptance is shown.
  const [accepted, setAccepted] = useState("");
  const done = (title: string) => { setAccepted(title); templates.reload(); lineage.reload(); };
  return (
    <OverviewGrid>
      <WatchCard title="Templates" icon={<IconTemplate size={16} aria-hidden="true" />} load={templates}>
        {(list) => (
          <>
            <Hero value={list.filter((t) => t.status === "ACTIVE").length} caption="active template versions" />
            <Segments parts={Object.entries(STATUS).map(([label, tone]) => ({ label, tone, count: list.filter((t) => t.status === label).length }))} />
            <ShortList empty="No templates published yet. Your CI pipeline publishes them." rows={list.map((t) => ({ key: t.id, label: `${t.name} ${t.semver}`, note: `${t.runtime} · ${t.variant} · ${t.ownerGroup}`, value: <Pill tone={STATUS[t.status] ?? "gray"}>{t.status}</Pill> }))} />
            <CardButton onClick={() => setCommand("instantiate")}>Create a service</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Lineage" icon={<IconGitFork size={16} aria-hidden="true" />} load={lineage}>
        {(list) => (
          <>
            <Hero value={list.length} caption="services built from templates" />
            <Segments parts={[{ label: "On path", tone: "green", count: list.filter((s) => !s.offPath).length }, { label: "Off path", tone: "yellow", count: list.filter((s) => s.offPath).length }]} />
            <ShortList empty="No service has been created from a template yet." rows={list.map((s) => ({ key: s.id, label: s.serviceName, note: `${s.namespace} · ${s.templateId} ${s.templateVersion}`, value: s.offPath ? <Pill tone="yellow">Off path</Pill> : undefined }))} />
            <CardButton onClick={() => setCommand("upgrade-fleet")}>Upgrade services</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Lifecycle" icon={<IconToggleRight size={16} aria-hidden="true" />} load={templates}>
        {(list) => (
          <>
            <Hero value={list.filter((t) => t.status === "DEPRECATED" || t.status === "YANKED").length} caption="deprecated or yanked" />
            <Text size="sm" c="dimmed" mb={12} role="status">{accepted ? `Accepted: ${accepted.toLowerCase()}.` : "A yanked version can no longer create services."}</Text>
            <CardButton onClick={() => setCommand("lifecycle")}>Change status</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Template policy" icon={<IconAdjustments size={16} aria-hidden="true" />} load={policy}>
        {(saved) => saved.configured ? (
          <>
            <Text size="sm" c="dimmed" mb={12} role="status">Configured. These values limit publishing, new services and upgrades.</Text>
            <CardButton onClick={() => setEditing(true)}>Edit policy</CardButton>
          </>
        ) : (
          <EmptyState message="Not configured. Publishing, creating services and upgrades wait until a tenant admin saves the policy." action={{ label: "Configure", onClick: () => setEditing(true) }} />
        )}
      </WatchCard>
      {editing && policy.data && <TemplatePolicyDialog token={token} baseUrl={baseUrl} policy={policy.data} onClose={() => setEditing(false)} onSaved={policy.reload} />}
      {command && <CommandDialog command={command} templates={templates.data ?? []} token={token} baseUrl={baseUrl} onClose={() => setCommand(undefined)} onDone={() => done(COMMANDS[command].title)} />}
    </OverviewGrid>
  );
}
