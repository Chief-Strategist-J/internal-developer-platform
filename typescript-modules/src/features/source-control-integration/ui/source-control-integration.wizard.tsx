"use client";

import React, { useState } from "react";
import { Button, Fieldset, Group, Select, Stack, TextInput } from "@mantine/core";
import { ConnectionDraft, Detection, Provider } from "../models/source-control-integration.model";
import { applyDetection, EMPTY_CONNECTION_DRAFT, hasProblems, selectProvider, validateConnection } from "../controller/source-control-integration.controller";

export interface WizardProps {
  providers: readonly Provider[];
  /** Paths of secrets-management entries the user may pick as credential. */
  secretPaths: readonly string[];
  busy?: boolean;
  onDetect: (url: string) => Promise<Detection | null>;
  onSubmit: (draft: ConnectionDraft) => void;
}

/** The credential is a Select over secrets-management paths; there is deliberately no token or password input. */
export function ConnectionWizard({ providers, secretPaths, busy, onDetect, onSubmit }: WizardProps) {
  const [draft, setDraft] = useState<ConnectionDraft>(EMPTY_CONNECTION_DRAFT);
  const [repoUrl, setRepoUrl] = useState("");
  const [detectNote, setDetectNote] = useState("");
  const [shown, setShown] = useState(false);
  const provider = providers.find((p) => p.type === draft.providerType);
  const problems = validateConnection(draft, providers, secretPaths);
  const err = (k: keyof ConnectionDraft) => (shown ? problems[k] : undefined);

  const detect = async () => {
    const found = repoUrl.trim() ? await onDetect(repoUrl.trim()) : null;
    if (!found) { setDetectNote("Could not recognise that address. Choose the provider yourself."); return; }
    setDraft((d) => applyDetection(d, providers, found));
    setDetectNote(`Detected ${found.owner}/${found.name}.`);
  };

  return (
    <Fieldset legend="Register connection">
      <form noValidate onSubmit={(e) => { e.preventDefault(); setShown(true); if (!hasProblems(problems)) onSubmit(draft); }}>
        <Stack>
          <Group align="end">
            <TextInput label="Repository address (optional)" description="Paste a repository URL to pre-fill the provider and host." w={360} value={repoUrl} onChange={(e) => setRepoUrl(e.currentTarget.value)} />
            <Button type="button" variant="default" onClick={() => void detect()}>Detect</Button>
          </Group>
          {detectNote && <span role="status">{detectNote}</span>}
          <TextInput label="Name" required error={err("name")} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.currentTarget.value })} />
          <Select label="Provider" required error={err("providerType")} data={providers.map((p) => ({ value: p.type, label: p.displayName }))} value={draft.providerType || null}
            onChange={(v) => setDraft(selectProvider(draft, providers, v ?? ""))} />
          <Select label="Sign-in method" required error={err("authScheme")} disabled={!provider} data={(provider?.authSchemes ?? []).map((s) => ({ value: s, label: s }))} value={draft.authScheme || null}
            onChange={(v) => setDraft({ ...draft, authScheme: v ?? "" })} />
          <TextInput label="Host address" required error={err("baseUrl")} description={provider?.selfHosted ? "Your own server, for example https://git.example.com." : undefined} readOnly={Boolean(provider && !provider.selfHosted)}
            value={draft.baseUrl} onChange={(e) => setDraft({ ...draft, baseUrl: e.currentTarget.value })} />
          <Select label="Credential (stored secret)" required searchable error={err("credentialRef")} description="Choose a secret from Secrets. The platform never accepts a token here."
            data={secretPaths.map((s) => ({ value: s, label: s }))} value={draft.credentialRef || null} onChange={(v) => setDraft({ ...draft, credentialRef: v ?? "" })} />
          <Group><Button type="submit" loading={busy}>Verify and connect</Button></Group>
        </Stack>
      </form>
    </Fieldset>
  );
}
