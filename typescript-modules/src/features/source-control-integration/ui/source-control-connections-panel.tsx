"use client";

import { useEffect, useMemo, useState } from "react";
import { Group, Stack } from "@mantine/core";
import { IconRefresh } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SourceControlHttpAdapter } from "../adapter/source-control-integration.adapter";
import { SourceControlIntegrationController } from "../controller/source-control-integration.controller";
import { SecretRefsPort } from "../models/source-control-integration.model";
import { SourceControlIntegrationState } from "../state/source-control-integration.state";
import { ConnectionsPanel } from "./components/connections-panel";

export interface SourceControlConnectionsPanelProps {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  secretRefsPort?: SecretRefsPort;
}

export function SourceControlConnectionsPanel({
  token,
  baseUrl,
  onSignIn,
  secretRefsPort
}: SourceControlConnectionsPanelProps) {
  const [, setTick] = useState(0);

  const state = useMemo(() => new SourceControlIntegrationState(), []);
  const api = useMemo(() => new SourceControlHttpAdapter(baseUrl), [baseUrl]);
  const controller = useMemo(
    () => new SourceControlIntegrationController(state, api, secretRefsPort, () => setTick((t) => t + 1)),
    [state, api, secretRefsPort]
  );

  useEffect(() => {
    return () => controller.dispose();
  }, [controller]);

  useEffect(() => {
    if (!token) {
      state.reset();
      return;
    }
    void controller.loadConnectionsContext(token);
  }, [controller, state, token]);

  if (!token) {
    return <SignInRequired title="Sign in to manage Git connections" onSignIn={onSignIn} />;
  }

  const conn = state.connections.find((c) => c.publicId === state.selectedConn);
  const isKillSwitch = state.notice?.code === "SCI_KILL_SWITCH";

  return (
    <Stack gap={16} w="100%">
      {state.notice && (
        <NoticeAlert
          notice={{
            ok: state.notice.ok,
            text: state.notice.text,
            code: state.notice.code,
            status: state.notice.status,
            traceId: state.notice.traceId,
            severity: state.notice.ok ? "success" : isKillSwitch ? "warning" : "error"
          }}
          onClose={() => controller.clearNotice()}
          actions={
            state.notice.status === 401 || (state.notice.reloadTarget === "connection" && conn) ? (
              <Group gap={8}>
                {state.notice.status === 401 && (
                  <AppButton compact intent="secondary" onClick={onSignIn}>Sign in again</AppButton>
                )}
                {state.notice.reloadTarget === "connection" && conn && (
                  <AppButton
                    compact
                    intent="secondary"
                    leftSection={<IconRefresh size={12} aria-hidden="true" />}
                    onClick={() => void controller.reloadConnection(token, conn.publicId)}
                  >
                    Reload latest connection
                  </AppButton>
                )}
              </Group>
            ) : undefined
          }
        />
      )}

      <ConnectionsPanel
        providers={state.providers}
        secretPaths={state.secretPaths}
        connections={state.connections}
        selectedConn={state.selectedConn}
        busy={state.loading.mutating}
        loading={state.loading.connections || state.loading.bootstrap}
        hasMore={state.connectionsHasMore}
        staleConnection={conn ?? null}
        onSelectConn={(cid) => void controller.selectConnection(token, cid)}
        onLoadMore={() => void controller.loadConnections(token, "", true)}
        onReloadConnection={(cid) => void controller.reloadConnection(token, cid)}
        onDetect={(url) => controller.detectUrl(token, url)}
        onCreate={async (draft) => { await controller.createConnection(token, draft); }}
        onExchangeOAuth={(draft) => controller.exchangeGitHubOAuth(token, draft)}
        onUpdate={async (c, draft) => Boolean(await controller.updateConnection(token, c, draft))}
        onAct={(c, action) => controller.runConnectionAction(token, c, action)}
      />
    </Stack>
  );
}
