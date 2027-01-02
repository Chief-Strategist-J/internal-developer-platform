import { Anchor, Center, Stack, Title } from "@mantine/core";
import { EmptyState } from "../shared/ui/problem-alert";

export default function NotFound() {
  return (
    <Center mih="60vh">
      <Stack align="center">
        <Title order={2}>Page not found</Title>
        <EmptyState message="This address does not exist in the portal." />
        <Anchor href="/">Back to the portal</Anchor>
      </Stack>
    </Center>
  );
}
