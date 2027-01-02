"use client";

import { useState } from "react";
import { Group, Stack, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import type { AdminConnection, AdminConnectionInput } from "../adapter/identity-integration.adapter";

export function AdminConnectionForm({ connection, busy, onSave }: { readonly connection: AdminConnection; readonly busy: boolean; readonly onSave: (input: AdminConnectionInput) => void }) {
  const [baseUrl, setBaseUrl] = useState(connection.baseUrl);
  const [realm, setRealm] = useState(connection.realm);
  const [clientId, setClientId] = useState(connection.clientId);
  const [clientSecret, setClientSecret] = useState("");
  const [hours, setHours] = useState<number | string>(connection.inviteLifetimeHours ?? "");

  return (
    <form onSubmit={(e) => {
      e.preventDefault();
      onSave({ baseUrl, realm, clientId, clientSecret, inviteLifetimeHours: typeof hours === "number" ? hours : null, version: connection.version });
      setClientSecret("");
    }}>
      <Stack gap={8}>
        <Text size="sm" fw={600}>Keycloak admin connection</Text>
        <Group align="flex-end" gap={8} wrap="wrap">
          <AppTextInput label="Server URL" required value={baseUrl} onChange={(e) => setBaseUrl(e.currentTarget.value)} />
          <AppTextInput label="Realm" required value={realm} onChange={(e) => setRealm(e.currentTarget.value)} />
          <AppTextInput label="Client ID" required value={clientId} onChange={(e) => setClientId(e.currentTarget.value)} />
          <AppSecretInput label="Client secret" autoComplete="off" required={!connection.configured} placeholder={connection.configured ? "Saved; leave empty to keep" : ""} value={clientSecret} onChange={(e) => setClientSecret(e.currentTarget.value)} />
          <AppNumberInput label="Invite link lifetime (hours)" description="Empty uses the realm setting" min={1} allowDecimal={false} value={hours} onChange={setHours} />
          <AppButton type="submit" intent="secondary" loading={busy}>Save connection</AppButton>
        </Group>
      </Stack>
    </form>
  );
}
