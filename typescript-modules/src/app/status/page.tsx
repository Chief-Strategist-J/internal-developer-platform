/**
 * Blueprint: the private status link: reads the token from the URL fragment, so it never reaches a server log by URL.
 * Invariants: no sign in, no other data; any refusal shows the server's message.
 */
"use client";

import { useEffect, useState } from "react";
import { Container, Text } from "@mantine/core";
import { getSharedStatus } from "../../features/centralized-observability/adapter/status.adapter";
import type { StatusView } from "../../features/centralized-observability/models/status.model";
import { StatusViewBody } from "../../features/centralized-observability/ui/status-view";

export default function SharedStatusPage() {
  const [view, setView] = useState<StatusView>();
  const [failed, setFailed] = useState("");
  useEffect(() => {
    getSharedStatus("", window.location.hash.slice(1)).then(setView, (e: Error) => setFailed(e.message));
  }, []);
  return (
    <Container component="main" size="sm" py={32}>
      {view ? <StatusViewBody view={view} /> : <Text role={failed ? "alert" : "status"}>{failed || "Loading…"}</Text>}
    </Container>
  );
}
