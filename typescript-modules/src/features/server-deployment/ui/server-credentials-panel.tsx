"use client";

import { useState } from "react";
import { Group, Paper, Stack } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import { rotationKeyError } from "../models/server-deployment.discovery.model";
import { useOpsFeedback } from "./use-ops";

/** Write-only SSH private key validation and rotation for a trusted server. */
export function ServerCredentialsPanel({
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
  const [privateKey, setPrivateKey] = useState("");
  const keyErr = privateKey ? rotationKeyError(privateKey) : undefined;

  return (
    <Disclosure label="Rotate SSH key">
      <Paper withBorder p={UI_SPACE.lg}>
        <Stack gap={UI_SPACE.sm}>
          {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
          {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}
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
            <AppButton
              compact
              intent="secondary"
              disabled={!privateKey || Boolean(keyErr)}
              loading={fb.busy["rot-val"]}
              onClick={() => void fb.run("rot-val", () => ops.validateRotateCredentials(serverId, { privateKey }), "New private key passed validation.")}
            >
              Validate key
            </AppButton>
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
      </Paper>
    </Disclosure>
  );
}
