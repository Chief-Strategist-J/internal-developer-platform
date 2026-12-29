                                                                                                                                                                                        /**
 * Header popover for configuring live cloud infrastructure connections.
 * Google (GCP) reads and persists tenant settings via SelfServiceProvisioningHttpAdapter;
 * AWS reports backend capability honestly without faking persistence.
 */
"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Popover, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { IconBrandAws, IconBrandGoogle, IconCloud, IconGitBranch } from "@tabler/icons-react";
import {
  SelfServiceProvisioningHttpAdapter,
  validateGcpConnectionInput,
  type GCPConnectionModel
} from "../features/self-service-provisioning/index";
import { tracedFetch } from "../infra/observability/instrument/browser";
import { ActionLifecycle, AppButton } from "../shared/ui/action-button";
import { AppNumberInput, AppTextInput } from "../shared/ui/inputs";
import { AppSecretInput } from "../shared/ui/inputs/secret-input";

export interface ConnectInfraProps {
  readonly token: string;
  readonly baseUrl: string;
  readonly onOpenInfra?: () => void;
}

export function ConnectInfra({ token, baseUrl, onOpenInfra }: Readonly<ConnectInfraProps>) {
  const api = useMemo(() => new SelfServiceProvisioningHttpAdapter(baseUrl), [baseUrl]);
  const [opened, setOpened] = useState(false);
  const [connection, setConnection] = useState<GCPConnectionModel | null>(null);
  const [checked, setChecked] = useState(false);
  const [argoStatus, setArgoStatus] = useState<"unknown" | "connected" | "unconfigured">("unknown");

  const [projectId, setProjectId] = useState("");
  const [apiBaseUrl, setApiBaseUrl] = useState("");
  const [credential, setCredential] = useState("");
  const [pollIntervalSeconds, setPollIntervalSeconds] = useState<number | "">("");
  const [operationTimeoutSeconds, setOperationTimeoutSeconds] = useState<number | "">("");
  const [shown, setShown] = useState(false);
  const [busy, setBusy] = useState(false);
  const [lifecycle, setLifecycle] = useState<ActionLifecycle>("idle");
  const [status, setStatus] = useState<{ text: string; bad?: boolean }>({ text: "" });

  const fail = (error: Error) => {
    setLifecycle("error");
    setStatus({ text: error.message, bad: true });
  };

  const applyConnection = useCallback((next: GCPConnectionModel | null) => {
    setConnection(next);
    if (!next) return;
    setProjectId(next.projectId);
    setApiBaseUrl(next.apiBaseUrl);
    setPollIntervalSeconds(next.pollIntervalSeconds);
    setOperationTimeoutSeconds(next.operationTimeoutSeconds);
  }, []);

  const refresh = useCallback(async () => {
    if (!token) return;
    const res = await api.getGcpConnection(token);
    if (!res.success) {
      fail(res.error);
      setChecked(true);
      return;
    }
    applyConnection(res.data);
    setChecked(true);
    setStatus({ text: res.data ? `Connected to GCP project "${res.data.projectId}".` : "GCP connection is not configured." });
    const argoRes = await tracedFetch(`${baseUrl}/api/v1/reconciliations`, {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store"
    }).catch(() => null);
    setArgoStatus(argoRes?.ok ? "connected" : "unconfigured");
  }, [api, applyConnection, baseUrl, token]);

  useEffect(() => {
    if (!token) {
      setConnection(null);
      setChecked(false);
      setProjectId("");
      setApiBaseUrl("");
      setCredential("");
      setPollIntervalSeconds("");
      setOperationTimeoutSeconds("");
      setShown(false);
      setLifecycle("idle");
      setStatus({ text: "" });
      return;
    }
    let active = true;
    void api.getGcpConnection(token).then((res) => {
      if (!active) return;
      if (res.success) {
        applyConnection(res.data);
        setStatus({ text: res.data ? `Connected to GCP project "${res.data.projectId}".` : "GCP connection is not configured." });
      }
      setChecked(true);
    });
    return () => {
      active = false;
    };
  }, [api, applyConnection, token]);

  const errors = validateGcpConnectionInput({
    projectId,
    apiBaseUrl,
    credential,
    pollIntervalSeconds,
    operationTimeoutSeconds
  });

  const handleSaveGcp = async (e: React.FormEvent) => {
    e.preventDefault();
    setShown(true);
    if (Object.keys(errors).length > 0) return;
    setBusy(true);
    setLifecycle("loading");
    try {
      const res = await api.putGcpConnection(token, {
        projectId,
        apiBaseUrl,
        credential,
        pollIntervalSeconds: Number(pollIntervalSeconds),
        operationTimeoutSeconds: Number(operationTimeoutSeconds)
      }, connection?.version);
      if (!res.success) {
        fail(res.error);
        return;
      }
      applyConnection(res.data);
      setCredential("");
      setShown(false);
      setLifecycle("created");
      setStatus({ text: `Connected to GCP project "${res.data.projectId}" (${res.data.credentialRef}).` });
    } finally {
      setBusy(false);
    }
  };

  const openInfraPage = () => {
    setOpened(false);
    onOpenInfra?.();
  };

  const triggerBadge = token && checked ? (
    <Badge size="xs" variant="dot" color={connection ? "green" : "gray"}>
      {connection ? "GCP" : "Unset"}
    </Badge>
  ) : undefined;

  return (
    <Popover
      width="min(420px, calc(100vw - 24px))"
      position="bottom-end"
      shadow="none"
      trapFocus
      opened={opened}
      onChange={(next) => {
        setOpened(next);
        if (next && token) void refresh();
      }}
    >
      <Popover.Target>
        <AppButton
          compact
          intent="secondary"
          leftSection={<IconCloud size={14} aria-hidden="true" />}
          rightSection={triggerBadge}
          onClick={() => {
            const next = !opened;
            setOpened(next);
            if (next && token) void refresh();
          }}
        >
          Connect Infra
        </AppButton>
      </Popover.Target>
      <Popover.Dropdown p={16}>
        {!token ? (
          <Text size="sm" c="dimmed">Sign in first.</Text>
        ) : (
          <Tabs defaultValue="gcp" keepMounted={false}>
            <Tabs.List mb={12}>
              <Tabs.Tab value="gcp" leftSection={<IconBrandGoogle size={14} aria-hidden="true" />}>
                Google (GCP)
              </Tabs.Tab>
              <Tabs.Tab value="aws" leftSection={<IconBrandAws size={14} aria-hidden="true" />}>
                AWS
              </Tabs.Tab>
              <Tabs.Tab value="argocd" leftSection={<IconGitBranch size={14} aria-hidden="true" />}>
                ArgoCD
              </Tabs.Tab>
            </Tabs.List>

            <Tabs.Panel value="gcp">
              <Stack gap={8}>
                <Group justify="space-between" align="center" gap={8}>
                  <Text size="sm" fw={600}>Google Cloud Platform</Text>
                  <Badge size="xs" variant="dot" color={connection ? "green" : "gray"}>
                    {connection ? "Connected" : "Not configured"}
                  </Badge>
                </Group>
                {connection && (
                  <Alert p={8} variant="light" color="green">
                    <Stack gap={2}>
                      <Text size="xs" fw={600}>Active project: {connection.projectId}</Text>
                      <Text size="xs">Credential ref: <Code>{connection.credentialRef}</Code></Text>
                    </Stack>
                  </Alert>
                )}
                <form noValidate onSubmit={(e) => void handleSaveGcp(e)}>
                  <Stack gap={8}>
                    <AppTextInput
                      compact
                      clearable
                      label="GCP Project ID"
                      required
                      error={shown ? errors.projectId : undefined}
                      value={projectId}
                      onChange={(e) => {
                        setLifecycle("idle");
                        setProjectId(e.currentTarget.value);
                      }}
                    />
                    <AppTextInput
                      compact
                      clearable
                      label="Container API base URL"
                      required
                      error={shown ? errors.apiBaseUrl : undefined}
                      value={apiBaseUrl}
                      onChange={(e) => {
                        setLifecycle("idle");
                        setApiBaseUrl(e.currentTarget.value);
                      }}
                    />
                    <AppSecretInput
                      compact
                      label="GCP credential"
                      description="Write-only credential stored in Secrets Management."
                      required
                      autoComplete="off"
                      error={shown ? errors.credential : undefined}
                      value={credential}
                      onChange={(e) => {
                        setLifecycle("idle");
                        setCredential(e.currentTarget.value);
                      }}
                    />
                    <SimpleGrid cols={2} spacing={8}>
                      <AppNumberInput
                        compact
                        showStepper
                        allowDecimal={false}
                        min={1}
                        label="Poll interval (s)"
                        required
                        error={shown ? errors.pollIntervalSeconds : undefined}
                        value={pollIntervalSeconds}
                        onChange={(v) => {
                          setLifecycle("idle");
                          setPollIntervalSeconds(v === "" ? "" : Number(v));
                        }}
                      />
                      <AppNumberInput
                        compact
                        showStepper
                        allowDecimal={false}
                        min={1}
                        label="Timeout (s)"
                        required
                        error={shown ? errors.operationTimeoutSeconds : undefined}
                        value={operationTimeoutSeconds}
                        onChange={(v) => {
                          setLifecycle("idle");
                          setOperationTimeoutSeconds(v === "" ? "" : Number(v));
                        }}
                      />
                    </SimpleGrid>
                    <AppButton
                      type="submit"
                      fullWidth
                      loading={busy}
                      lifecycle={lifecycle}
                      loadingText="Saving…"
                      createdText="Connected"
                      errorText="Retry save"
                    >
                      {connection ? "Update GCP connection" : "Save GCP connection"}
                    </AppButton>
                    {status.text && (
                      <Text size="sm" c={status.bad ? "red" : "dimmed"} role="status">
                        {status.text}
                      </Text>
                    )}
                    {onOpenInfra && (
                      <AppButton compact intent="ghost" fullWidth onClick={openInfraPage}>
                        Open Self-service provisioning
                      </AppButton>
                    )}
                  </Stack>
                </form>
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="aws">
              <Stack gap={8}>
                <Group justify="space-between" align="center" gap={8}>
                  <Text size="sm" fw={600}>Amazon Web Services</Text>
                  <Badge size="xs" variant="dot" color="gray">Not configured</Badge>
                </Group>
                <Alert p={8} variant="light" color="orange" title="AWS backend connection API not configured">
                  <Text size="xs">
                    An AWS tenant connection endpoint is not yet implemented in the platform API. Cloud resources and Infrastructure as Code workflows can be inspected directly in Self-service.
                  </Text>
                </Alert>
                {onOpenInfra && (
                  <AppButton intent="secondary" fullWidth onClick={openInfraPage}>
                    Open Cloud Resources &amp; Self-service
                  </AppButton>
                )}
              </Stack>
            </Tabs.Panel>

            <Tabs.Panel value="argocd">
              <Stack gap={8}>
                <Group justify="space-between" align="center" gap={8}>
                  <Text size="sm" fw={600}>ArgoCD GitOps</Text>
                  <Badge size="xs" variant="dot" color={argoStatus === "connected" ? "green" : argoStatus === "unconfigured" ? "orange" : "gray"}>
                    {argoStatus === "connected" ? "Connected" : argoStatus === "unconfigured" ? "Needs setup" : "Checking"}
                  </Badge>
                </Group>
                <Alert p={8} variant="light" color={argoStatus === "connected" ? "green" : "blue"} title="Self-hosted or external ArgoCD">
                  <Text size="xs">
                    {argoStatus === "connected"
                      ? "GitOps reconciliations are answering from your configured ArgoCD instance."
                      : "Self-hosted ArgoCD is managed via scripts/run/dev.sh backend (port-forwarded from the cluster). To connect an external ArgoCD server, provide ARGOCD_SERVER_URL and ARGOCD_TOKEN when starting the backend."}
                  </Text>
                </Alert>
              </Stack>
            </Tabs.Panel>
          </Tabs>
        )}
      </Popover.Dropdown>
    </Popover>
  );
}
