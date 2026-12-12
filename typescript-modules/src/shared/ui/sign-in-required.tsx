"use client";

import React from "react";
import { Alert, Button, Group, Text } from "@mantine/core";

export function SignInRequired({ title, onSignIn }: { title: string; onSignIn: () => void }) {
  return (
    <Alert role="status" color="olive" title={title}>
      <Group justify="space-between" wrap="wrap" mt="xs">
        <Text size="sm">Sign in with your platform session to view and manage live resources.</Text>
        <Button onClick={onSignIn}>Sign in</Button>
      </Group>
    </Alert>
  );
}
