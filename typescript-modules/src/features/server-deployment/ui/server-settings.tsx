"use client";

import { Stack } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SettingsPanel } from "../../../shared/ui/settings-panel";
import type { ServerDeploymentController } from "../controller/server-deployment.controller";
import { SETTING_SPECS } from "../models/server-deployment.model";
import type { ServerDeploymentState } from "../state/server-deployment.state";

/** Tenant overrides of the certificate and web server defaults; the values and defaults come from the backend. */
export function ServerSettings({ state, controller }: Readonly<{ state: ServerDeploymentState; controller: ServerDeploymentController }>) {
  const { settings, settingsResets } = state;
  const error = state.errors["settings"];
  return (
    <Stack gap={UI_SPACE.sm}>
      <SectionHeader title="Server settings" actions={settings && <AppButton intent="secondary" confirmTitle="Reset to defaults" confirmLabel="Reset" confirmMessage="Remove your overrides and use the platform defaults?" onClick={() => void controller.resetSettings()}>Reset to defaults</AppButton>} />
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      {settings && <SettingsPanel key={settingsResets} specs={SETTING_SPECS} live={settings} onSave={(changes) => controller.saveSettings(changes)} />}
    </Stack>
  );
}
