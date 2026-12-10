"use client";

import React, { useState } from "react";
import { Alert, Box, Button, Flex, Group, Paper, SimpleGrid, Stack, Stepper, Text, Title } from "@mantine/core";
import { IconCheck } from "@tabler/icons-react";
import GUIDES from "../guides.json";
import TITLES from "../plain-titles.json";
import { actionsOf, AddRecord } from "./add-record";

interface Task { goal: string; steps: string[][] }
type Views = ReadonlyArray<{ id: string; content: React.ReactNode }>;

const VIEW_TITLES: Readonly<Record<string, string>> = { status: "Check the result", trigger: "Roll back", activity: "Watch the progress" };
const isForm = (target: string) => target.startsWith("/");
const titleOf = (target: string) => (TITLES as unknown as Record<string, string[]>)[target]?.[0] ?? VIEW_TITLES[target] ?? target;

const LOOK: Task = { goal: "See what is happening", steps: [["Look at the latest information.", "status"]] };

/** Every feature gets a flow: its written tasks, then any action they leave out, else a look at its status. */
export function guideFor(feature: string): Task[] {
  const written = (GUIDES as Record<string, Task[]>)[feature] ?? [];
  const covered = new Set(written.flatMap((t) => t.steps.map((s) => s[1])));
  const others = actionsOf(feature).filter(([path]) => !covered.has(path)).map(([path, a]) => ({ goal: a.title, steps: [[a.help ?? a.title, path]] }));
  const all = [...written, ...others];
  return all.length > 0 ? all : [LOOK];
}

/** The current step's form on the left, the task's steps on the right (steps first on a phone). */
function Flow({ task, token, views }: { task: Task; token: string | undefined; views: Views }) {
  const [at, setAt] = useState(0);
  const [done, setDone] = useState<ReadonlySet<number>>(new Set());
  const targets = task.steps.map((s) => s[1] ?? "");
  const finished = (i: number) => done.has(i) || (!isForm(targets[i]!) && i < at);
  // A step opens once every form before it has been sent.
  const reachable = (i: number) => targets.slice(0, i).every((t, j) => !isForm(t) || done.has(j));
  const last = targets.length - 1;

  return (
    <Flex direction={{ base: "column", md: "row-reverse" }} gap="md" align="stretch">
      <Paper withBorder p="lg" w={{ base: "100%", md: "50%" }} style={{ flexShrink: 0 }}>
        {/* The list stays in view while a long form scrolls. */}
        <Stepper active={at} onStepClick={setAt} orientation="vertical" pos={{ base: "static", md: "sticky" }} top={72}>
          {targets.map((target, i) => <Stepper.Step key={i} label={titleOf(target)} description={task.steps[i]?.[0] !== `${titleOf(target)}.` ? task.steps[i]?.[0] : undefined} allowStepSelect={reachable(i)} {...(finished(i) ? { icon: <IconCheck size={16} /> } : {})} />)}
        </Stepper>
      </Paper>

      <Paper withBorder p="lg" flex={1} miw={0} w={{ base: "100%", md: "auto" }} style={{ display: "flex", flexDirection: "column" }}>
        <Text size="xs" c="dimmed">Step {at + 1} of {targets.length}</Text>
        <Title order={4}>{titleOf(targets[at]!)}</Title>
        <Box h="var(--mantine-spacing-md)" />
        {/* Forms stay mounted, so going back keeps what was typed. */}
        {targets.map((target, i) => isForm(target) && token ? (
          <Box key={i} display={i === at ? "block" : "none"}>
            <AddRecord path={target} token={token} open onAdded={() => setDone((d) => new Set(d).add(i))} />
          </Box>
        ) : null)}
        {views.find((v) => v.id === targets[at])?.content}
        <Box h="var(--mantine-spacing-md)" />
        <Group justify="space-between" mt="auto" pt="md" style={{ borderTop: "1px solid var(--mantine-color-default-border)" }}>
          <Button variant="default" disabled={at === 0} onClick={() => setAt(at - 1)}>← Back</Button>
          {at < last && <Button disabled={!reachable(at + 1)} onClick={() => setAt(at + 1)}>Next →</Button>}
        </Group>
      </Paper>
    </Flex>
  );
}

export function HowTo({ tasks, token, views }: { tasks: Task[]; token: string | undefined; views: Views }) {
  const [goal, setGoal] = useState("");
  const task = tasks.find((t) => t.goal === goal) ?? tasks[0]!;
  return (
    <Stack gap="sm">
      {token === "" && <Alert>Please sign in first, using the button at the top right.</Alert>}
      {tasks.length > 1 && (
        <Box>
          <Text size="sm" fw={600} mb={6}>What do you want to do?</Text>
          <SimpleGrid cols={{ base: 1, xs: 2, md: 3, xl: 4 }} spacing={8} verticalSpacing={8}>
            {tasks.map((t) => <Button key={t.goal} fullWidth h="100%" mih={34} py={6} justify="flex-start" styles={{ label: { whiteSpace: "normal", textAlign: "left", lineHeight: 1.3 } }} variant={t === task ? "filled" : "default"} aria-pressed={t === task} onClick={() => setGoal(t.goal)}>{t.goal}</Button>)}
          </SimpleGrid>
        </Box>
      )}
      <Title order={4}>{task.goal}</Title>
      <Flow key={task.goal} task={task} token={token} views={views} />
    </Stack>
  );
}
