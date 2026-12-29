"use client";

import type { ReactNode } from "react";
import { Box, Divider, Group, List, Paper, SimpleGrid, Stack, Text, ThemeIcon, Title } from "@mantine/core";
import { IconCheck, IconSitemap } from "@tabler/icons-react";
import { AppButton } from "../shared/ui/action-button";
import { UI_SPACE } from "../shared/theme/theme";

const HIGHLIGHTS = [
  "Deploy a service from its code with policy and image checks",
  "Manage environments, secrets, domains and traffic in one place",
  "Every change is tied to a signed-in person and recorded"
];

/** The whole page for a signed-out visitor. Passwords and signup forms stay on the identity provider's pages. */
export function Welcome({ onSignIn, notice }: { onSignIn: () => void; notice: ReactNode }) {
  return (
    <SimpleGrid cols={{ base: 1, md: 2 }} spacing={0} mih="100vh">
      <Stack justify="center" p={{ base: 24, md: 64 }} gap={24} bg="var(--bg-surface)" className="welcome-brand-pane">
        <Group gap={8}>
          <ThemeIcon size={40} radius="md" variant="light" color="olive"><IconSitemap size={22} /></ThemeIcon>
          <Text size="lg" fw={600} style={{ fontFamily: "var(--font-display)" }}>Platform Portal</Text>
        </Group>
        <Title order={1} maw={480} style={{ fontFamily: "var(--font-display)", letterSpacing: "-0.02em" }}>Your internal developer platform</Title>
        <List spacing={UI_SPACE.lg} size="sm" icon={<ThemeIcon size={20} radius="xl" variant="light" color="olive"><IconCheck size={12} /></ThemeIcon>}>
          {HIGHLIGHTS.map((text) => <List.Item key={text}>{text}</List.Item>)}
        </List>
      </Stack>
      <Stack component="main" justify="center" align="center" p={24}>
        <Box w="100%" maw={400}>
          {notice}
          <Paper withBorder radius="lg" p={32}>
            <Stack gap={16}>
              <Box>
                <Title order={2} size="h3">Sign in</Title>
                <Text size="sm" c="dimmed" mt={4}>You&apos;ll enter your email and password on the secure sign-in page.</Text>
              </Box>
              <AppButton fullWidth size="md" onClick={onSignIn}>Sign in</AppButton>
              <Divider label="New to the platform?" labelPosition="center" />
              <AppButton fullWidth size="md" intent="secondary" onClick={() => window.location.assign("/auth/start?mode=signup")}>Create account</AppButton>
              <Text size="xs" c="dimmed">After signing up, confirm your email. An administrator then approves your access. Forgot your password? Reset it on the sign-in page.</Text>
            </Stack>
          </Paper>
        </Box>
      </Stack>
    </SimpleGrid>
  );
}
