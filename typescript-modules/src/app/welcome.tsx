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
    <SimpleGrid cols={{ base: 1, md: 2 }} spacing={0} mih="100vh" bg="var(--bg-canvas)">
      <Stack
        justify="center"
        p={{ base: 24, md: 64 }}
        gap={24}
        className="welcome-brand-pane"
        style={{
          background: "radial-gradient(640px circle at 18% 22%, var(--color-primary-soft), transparent 65%), var(--bg-surface)"
        }}
      >
        <Group gap={10}>
          <ThemeIcon size={32} radius="sm" variant="light" color="olive"><IconSitemap size={18} /></ThemeIcon>
          <Text size="md" fw={600} style={{ fontFamily: "var(--font-display)", letterSpacing: "-0.02em" }}>Platform Portal</Text>
        </Group>
        <Title
          order={1}
          maw={480}
          style={{
            fontFamily: "var(--font-display)",
            fontSize: "clamp(28px, 3vw, 38px)",
            lineHeight: 1.12,
            fontWeight: 600,
            letterSpacing: "-0.03em",
            color: "var(--text-primary)"
          }}
        >
          Your internal developer platform
        </Title>
        <List
          spacing={UI_SPACE.lg}
          size="sm"
          c="var(--text-secondary)"
          icon={<IconCheck size={16} stroke={2} style={{ color: "var(--color-primary)", marginTop: 2 }} aria-hidden="true" />}
        >
          {HIGHLIGHTS.map((text) => <List.Item key={text}>{text}</List.Item>)}
        </List>
      </Stack>
      <Stack component="main" justify="center" align="center" p={24}>
        <Box w="100%" maw={400}>
          {notice}
          <Paper
            withBorder
            radius="lg"
            p={32}
            bg="var(--bg-surface)"
            style={{ borderColor: "var(--border-subtle)", boxShadow: "var(--shadow-card)" }}
          >
            <Stack gap={16}>
              <Box>
                <Title order={2} size="h3" fw={600} style={{ fontFamily: "var(--font-display)", letterSpacing: "-0.02em" }}>Sign in</Title>
                <Text size="sm" c="dimmed" mt={4}>You&apos;ll enter your email and password on the secure sign-in page.</Text>
              </Box>
              <AppButton fullWidth size="md" onClick={onSignIn}>Sign in</AppButton>
              <Divider label="New to the platform?" labelPosition="center" color="var(--border-subtle)" />
              <AppButton fullWidth size="md" intent="secondary" onClick={() => window.location.assign("/auth/start?mode=signup")}>Create account</AppButton>
              <Text size="xs" c="dimmed">After signing up, confirm your email. An administrator then approves your access. Forgot your password? Reset it on the sign-in page.</Text>
            </Stack>
          </Paper>
        </Box>
      </Stack>
    </SimpleGrid>
  );
}
