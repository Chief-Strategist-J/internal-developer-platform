"use client";

import React, { useState } from "react";
import { Box, Collapse, Stack } from "@mantine/core";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { UI_SPACE } from "../theme/theme";
import { AppButton } from "./action-button";

/** Optional or advanced content, closed until asked for. `forceOpen` opens it when something inside needs attention. */
export function Disclosure({ label, forceOpen = false, children }: Readonly<{ label: string; forceOpen?: boolean; children: React.ReactNode }>) {
  const [chosen, setChosen] = useState<boolean | null>(null);
  const open = chosen ?? forceOpen;
  const Icon = open ? IconChevronDown : IconChevronRight;
  return (
    <Stack gap={UI_SPACE.sm}>
      <Box>
        <AppButton compact intent="subtle" aria-expanded={open} leftSection={<Icon size={14} aria-hidden="true" />} onClick={() => setChosen(!open)}>{label}</AppButton>
      </Box>
      <Collapse expanded={open}>
        <Stack gap={UI_SPACE.lg}>{children}</Stack>
      </Collapse>
    </Stack>
  );
}
