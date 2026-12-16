"use client";

import React from "react";
import { Badge } from "@mantine/core";
import {
  IconAlertTriangle, IconCheck, IconClock, IconPlayerPause, IconPlayerPlay, IconSlash, IconX
} from "@tabler/icons-react";
import {
  ConnectionState, LocalJobState, RunState, STATE_COLOR, STATE_LABEL
} from "../../models/source-control-integration.model";

const STATE_ICONS: Readonly<Record<ConnectionState | RunState | LocalJobState, typeof IconCheck>> = {
  ACTIVE: IconCheck,
  DEGRADED: IconAlertTriangle,
  SUSPENDED: IconPlayerPause,
  REVOKED: IconX,
  QUEUED: IconClock,
  RUNNING: IconPlayerPlay,
  SUCCEEDED: IconCheck,
  FAILED: IconX,
  CANCELLED: IconSlash
};

export function StateBadge({ state }: { state: ConnectionState | RunState | LocalJobState }) {
  const Icon = STATE_ICONS[state];
  return (
    <Badge
      size="xs"
      variant="light"
      color={STATE_COLOR[state]}
      leftSection={<Icon size={11} aria-hidden="true" />}
    >
      {STATE_LABEL[state]}
    </Badge>
  );
}
