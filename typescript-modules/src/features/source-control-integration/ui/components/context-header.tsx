"use client";

import { Badge, CopyButton, Grid, Group, Paper, Tooltip } from "@mantine/core";
import { IconCheck, IconLink, IconLock, IconRefresh } from "@tabler/icons-react";
import { AppActionIcon } from "../../../../shared/ui/action-button";
import { AppSelect } from "../../../../shared/ui/inputs";
import { Branch, Connection, Repository, STATE_LABEL } from "../../models/source-control-integration.model";

export interface ContextHeaderProps {
  connections: readonly Connection[];
  repos: readonly Repository[];
  branches: readonly Branch[];
  selectedConn: string;
  selectedRepo: string;
  branch: string;
  deepLinkUrl: string;
  loading: boolean;
  onSelectConn: (connectionId: string) => void;
  onSelectRepo: (repoId: string) => void;
  onSelectBranch: (branchName: string) => void;
  onRefresh: () => void;
}

export function ContextHeader(p: ContextHeaderProps) {
  const connOptions = p.connections.map((c) => ({
    value: c.publicId,
    label: `${c.name} (${STATE_LABEL[c.state]})`
  }));
  const filteredRepos = p.selectedConn
    ? p.repos.filter((r) => r.connectionId === p.selectedConn)
    : p.repos;
  const repoOptions = (filteredRepos.length > 0 ? filteredRepos : p.repos).map((r) => ({
    value: r.publicId,
    label: `${r.owner}/${r.name}`
  }));
  const branchOptions = p.branches.map((b) => ({
    value: b.name,
    label: `${b.name}${b.isDefault ? " (default)" : ""}${b.protected ? " [protected]" : ""}`
  }));
  const activeBranch = p.branches.find((b) => b.name === p.branch);

  return (
    <Paper
      withBorder
      w="100%"
      px={12}
      py={8}
      radius="md"
      bg="var(--bg-header-glass)"
      pos={{ base: "static", md: "sticky" }}
      top={52}
      style={{
        zIndex: 10,
        backdropFilter: "blur(10px) saturate(140%)",
        WebkitBackdropFilter: "blur(10px) saturate(140%)",
        borderColor: "var(--border-subtle)"
      }}
    >
      <Grid gutter={8} align="flex-end">
        <Grid.Col span={{ base: 12, sm: 4, md: 3 }}>
          <AppSelect
            compact
            label="Connection / Org"
            placeholder="Choose connection"
            searchable
            clearable
            data={connOptions}
            value={p.selectedConn || null}
            onChange={(v) => p.onSelectConn(v ?? "")}
          />
        </Grid.Col>
        <Grid.Col span={{ base: 12, sm: 4, md: 4 }}>
          <AppSelect
            compact
            label="Repository"
            placeholder="Choose repository"
            searchable
            clearable
            data={repoOptions}
            value={p.selectedRepo || null}
            onChange={(v) => p.onSelectRepo(v ?? "")}
          />
        </Grid.Col>
        <Grid.Col span={{ base: 12, sm: 4, md: 3 }}>
          <AppSelect
            compact
            label="Branch"
            placeholder="Choose branch"
            searchable
            disabled={!p.selectedRepo || !p.branches.length}
            leftSection={activeBranch?.protected ? <IconLock size={12} aria-hidden="true" /> : undefined}
            data={branchOptions}
            value={p.branch || null}
            onChange={(v) => p.onSelectBranch(v ?? "")}
          />
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 2 }}>
          <Group
            gap={6}
            mih={36}
            justify="flex-end"
            align="center"
            wrap="nowrap"
            style={{ paddingLeft: 4 }}
          >
            {activeBranch?.protected && (
              <Badge
                size="xs"
                radius="sm"
                variant="light"
                color="orange"
                leftSection={<IconLock size={10} aria-hidden="true" />}
              >
                Protected
              </Badge>
            )}
            <Tooltip label="Refresh active context">
              <AppActionIcon
                variant="default"
                aria-label="Refresh active context"
                loading={p.loading}
                onClick={p.onRefresh}
              >
                <IconRefresh size={14} aria-hidden="true" />
              </AppActionIcon>
            </Tooltip>
            <CopyButton value={p.deepLinkUrl} timeout={1800}>
              {({ copied, copy }) => (
                <Tooltip label={copied ? "Deep link copied" : "Copy deep link"}>
                  <AppActionIcon
                    variant={copied ? "light" : "default"}
                    color={copied ? "green" : undefined}
                    aria-label="Copy deep link"
                    onClick={copy}
                  >
                    {copied ? <IconCheck size={14} aria-hidden="true" /> : <IconLink size={14} aria-hidden="true" />}
                  </AppActionIcon>
                </Tooltip>
              )}
            </CopyButton>
          </Group>
        </Grid.Col>
      </Grid>
    </Paper>
  );
}
