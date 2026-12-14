"use client";

import React from "react";
import { Alert, Button, Group, Text } from "@mantine/core";
import { IconLock } from "@tabler/icons-react";

export function SignInRequired({ title, onSignIn }: { title: string; onSignIn: () => void }) {
  return (
    <Alert role="status" color="olive" title={title} icon={<IconLock size={16} />}>
      <Group justify="space-between" align="center" wrap="wrap" mt="xs">
        <Text size="sm">Sign in with your platform session to view and manage live resources.</Text>
        <Button size="xs" onClick={onSignIn}>Sign in</Button>
      </Group>
    </Alert>
  );
}
