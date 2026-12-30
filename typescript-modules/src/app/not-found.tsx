import { Anchor, Center, Stack, Text, Title } from "@mantine/core";

export default function NotFound() {
  return (
    <Center mih="60vh">
      <Stack align="center">
        <Title order={2}>Page not found</Title>
        <Text c="dimmed">This address does not exist in the portal.</Text>
        <Anchor href="/">Back to the portal</Anchor>
      </Stack>
    </Center>
  );
}
