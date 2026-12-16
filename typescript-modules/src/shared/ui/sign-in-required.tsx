"use client";

import React from "react";
import { Alert, Group, Text } from "@mantine/core";
import { IconLock } from "@tabler/icons-react";
import { AppButton } from "./action-button";

export function SignInRequired({ title, onSignIn }: { title: string; onSignIn: () => void }) {
  return (
    <Alert role="status" color="olive" p={16} title={title} icon={<IconLock size={16} />}>
      <Group justify="space-between" align="center" wrap="wrap" mt={8} gap={8}>
        <Text size="sm">Sign in with your platform session to view and manage live resources.</Text>
        <AppButton compact onClick={onSignIn}>Sign in</AppButton>
      </Group>
    </Alert>
  );
}
