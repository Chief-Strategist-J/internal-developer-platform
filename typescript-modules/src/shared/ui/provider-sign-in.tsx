import { Anchor, Group, Text } from "@mantine/core";

/** Plain links: the whole page leaves for the identity provider. */
export function ProviderSignIn() {
  return (
    <Group gap={16} wrap="wrap">
      <Anchor size="sm" href="/auth/start">Sign in with identity provider</Anchor>
      <Anchor size="sm" href="/auth/start?mode=signup">Create account</Anchor>
      <Text size="xs" c="dimmed">Forgot your password? Reset it on the provider&apos;s sign-in page.</Text>
    </Group>
  );
}
