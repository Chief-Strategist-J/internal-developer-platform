"use client";

import React, { useState } from "react";
import { Box, Flex, Group, Paper, SimpleGrid, Stack, Stepper } from "@mantine/core";
import { IconCheck } from "@tabler/icons-react";
import GUIDES from "../guides.json";
import TITLES from "../plain-titles.json";
import { UI_SPACE } from "../theme/theme";
import { AppButton } from "./action-button";
import { actionsOf, AddRecord } from "./add-record";
import { NoticeAlert } from "./problem-alert";
import { SectionHeader } from "./section-header";

interface Task { goal: string; steps: string[][] }
type Views = ReadonlyArray<{ id: string; content: React.ReactNode }>;

const VIEW_TITLES: Readonly<Record<string, string>> = { status: "Check the result", trigger: "Roll back", activity: "Watch the progress" };
const isForm = (target: string) => target.startsWith("/");
const titleOf = (target: string) => (TITLES as unknown as Record<string, string[]>)[target]?.[0] ?? VIEW_TITLES[target] ?? target;

const LOOK: Task = { goal: "See what is happening", steps: [["Look at the latest information.", "status"]] };

export function guideFor(feature: string): Task[] {
  const written = (GUIDES as Record<string, Task[]>)[feature] ?? [];
  const covered = new Set(written.flatMap((t) => t.steps.map((s) => s[1])));
  const others = actionsOf(feature).filter(([path]) => !covered.has(path)).map(([path, a]) => ({ goal: a.title, steps: [[a.help ?? a.title, path]] }));
  const all = [...written, ...others];
  return all.length > 0 ? all : [LOOK];
}

function Flow({ task, token, onSignIn, views }: { task: Task; token: string | undefined; onSignIn?: () => void; views: Views }) {
  const [at, setAt] = useState(0);
  const [done, setDone] = useState<ReadonlySet<number>>(new Set());
  const targets = task.steps.map((s) => s[1] ?? "");
  const finished = (i: number) => done.has(i) || (!isForm(targets[i]!) && i < at);
  const reachable = (i: number) => targets.slice(0, i).every((t, j) => !isForm(t) || done.has(j));
  const last = targets.length - 1;

  return (
    <Flex direction={{ base: "column", lg: "row-reverse" }} gap={16} align="stretch">
      <Paper withBorder p={16} w={{ base: "100%", lg: 320 }} style={{ flexShrink: 0 }}>
        <Stepper active={at} onStepClick={setAt} orientation="vertical" pos={{ base: "static", lg: "sticky" }} top={72}>
          {targets.map((target, i) => (
            <Stepper.Step
              key={i}
              label={titleOf(target)}
              description={task.steps[i]?.[0] !== `${titleOf(target)}.` ? task.steps[i]?.[0] : undefined}
              allowStepSelect={reachable(i)}
              {...(finished(i) ? { icon: <IconCheck size={16} aria-hidden="true" /> } : {})}
            />
          ))}
        </Stepper>
      </Paper>

      <Paper withBorder p={16} flex={1} miw={0} w={{ base: "100%", md: "auto" }} style={{ display: "flex", flexDirection: "column" }}>
        <Stack gap={8} flex={1}>
          <SectionHeader title={titleOf(targets[at]!)} subtitle={`Step ${at + 1} of ${targets.length}`} />
          {targets.map((target, i) => isForm(target) && token ? (
            <Box key={i} display={i === at ? "block" : "none"}>
              <AddRecord path={target} token={token} open maxCols={2} onSignIn={onSignIn} onAdded={() => setDone((d) => new Set(d).add(i))} />
            </Box>
          ) : null)}
          {views.find((v) => v.id === targets[at])?.content}
        </Stack>
        <Group justify="space-between" wrap="wrap" mt={UI_SPACE.lg} pt={UI_SPACE.sm} gap={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <AppButton compact intent="secondary" disabled={at === 0} onClick={() => setAt(at - 1)}>← Back</AppButton>
          {at < last && <AppButton compact disabled={!reachable(at + 1)} onClick={() => setAt(at + 1)}>Next →</AppButton>}
        </Group>
      </Paper>
    </Flex>
  );
}

export function HowTo({ tasks, token, onSignIn, views }: { tasks: Task[]; token: string | undefined; onSignIn?: () => void; views: Views }) {
  const [goal, setGoal] = useState("");
  const task = tasks.find((t) => t.goal === goal) ?? tasks[0]!;
  return (
    <Stack gap={16}>
      {token === "" && <NoticeAlert notice={{ ok: true, severity: "info", text: "Please sign in first, using the button at the top right." }} role="status" />}
      {tasks.length > 1 && (
        <Paper p={UI_SPACE.lg}>
          <Stack gap={UI_SPACE.sm}>
            <SectionHeader title="What do you want to do?" count={tasks.length} />
            <SimpleGrid cols={{ base: 1, sm: 2, md: 3, xl: 4 }} spacing={UI_SPACE.sm} verticalSpacing={UI_SPACE.sm}>
              {tasks.map((t) => (
                <AppButton
                  key={t.goal}
                  fullWidth
                  h="100%"
                  mih={40}
                  py={UI_SPACE.sm}
                  radius="md"
                  justify="flex-start"
                  styles={{ label: { whiteSpace: "normal", textAlign: "left", lineHeight: 1.3 } }}
                  intent={t === task ? "primary" : "secondary"}
                  aria-pressed={t === task}
                  onClick={() => setGoal(t.goal)}
                >
                  {t.goal}
                </AppButton>
              ))}
            </SimpleGrid>
          </Stack>
        </Paper>
      )}
      <SectionHeader title={task.goal} subtitle={`${task.steps.length} step${task.steps.length === 1 ? "" : "s"}`} />
      <Flow key={task.goal} task={task} token={token} onSignIn={onSignIn} views={views} />
    </Stack>
  );
}
