"use client";

/**
 * Mesh namespaces view: validate, enroll with an explicit confirmation, and unenroll.
 */
import { FormPage } from "../../../shared/ui/form-page";
import { useState } from "react";
import { Alert, Badge, Group, Stack, Table, Text } from "@mantine/core";
import { IconAlertTriangle } from "@tabler/icons-react";
import type { Result } from "../../../shared/client-kernel/index";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppCheckbox } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import type { MeshController } from "../controller/mesh.controller";
import type { MeshNamespace, MeshTarget, MeshValidation } from "../models/mesh.model";
import { useMeshRead } from "./mesh.data.view";

type Props = Readonly<{ controller: MeshController; target: MeshTarget; token: string }>;

function findingColor(severity: string): string {
  const s = severity.toLowerCase();
  if (s === "error" || s === "critical" || s === "high" || s === "blocker" || s === "fail") return THEME_STATUS_COLOR.danger;
  if (s === "warn" || s === "warning" || s === "medium") return THEME_STATUS_COLOR.warn;
  return THEME_STATUS_COLOR.info;
}

function findingRole(severity: string): "alert" | "status" {
  const s = severity.toLowerCase();
  if (s === "error" || s === "critical" || s === "high" || s === "blocker" || s === "fail" || s === "warn" || s === "warning") return "alert";
  return "status";
}

function EnrollDialog({ controller, target, token, onClose }: Props & { readonly onClose: (error: string) => void }) {
  const { result } = useMeshRead(() => controller.validate(target, token), `validate:${target.namespace}`);
  const [confirmed, setConfirmed] = useState(false);
  const validation = result?.success ? (result.data as MeshValidation) : null;
  const enroll = async () => {
    const res = await controller.enroll(target, token);
    onClose(res.success ? "" : res.error.message);
  };
  return (
    <FormPage opened centered trapFocus closeOnEscape title={`Enroll ${target.namespace}`} onClose={() => onClose("")}>
      <Stack gap={UI_SPACE.lg}>
        {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
        {validation?.findings.map((finding) => {
          const color = findingColor(finding.severity);
          const role = findingRole(finding.severity);
          return (
            <Alert
              key={finding.message}
              color={color}
              role={role}
              title={finding.severity}
              icon={role === "alert" ? <IconAlertTriangle size={16} aria-hidden="true" /> : undefined}
            >
              {finding.message}
            </Alert>
          );
        })}
        <AppCheckbox
          label={validation ? `Enroll ${target.namespace}. Its workloads must be restarted.` : "Checking the namespace"}
          checked={confirmed}
          disabled={!validation?.valid}
          onChange={(e) => setConfirmed(e.currentTarget.checked)}
        />
        <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
          <AppButton intent="secondary" onClick={() => onClose("")}>Cancel</AppButton>
          <AppButton disabled={!confirmed || !validation?.valid} onClick={() => void enroll()}>Enroll namespace</AppButton>
        </Group>
      </Stack>
    </FormPage>
  );
}

export function MeshNamespaces({ controller, target, token }: Props) {
  const { result, reload } = useMeshRead(() => controller.namespaces(target, token), `namespaces:${target.clusterId}`);
  const [enrolling, setEnrolling] = useState("");
  const [error, setError] = useState("");
  const finish = (message: string) => { setError(message); setEnrolling(""); reload(); };
  const unenroll = async (namespace: string) => {
    const res: Result<unknown, Error> = await controller.unenroll({ ...target, namespace }, token);
    finish(res.success ? "" : res.error.message);
  };
  const rows = result?.success ? (result.data as MeshNamespace[]) : [];
  return (
    <Stack gap={UI_SPACE.lg}>
      {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
      {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
      {!result && <TableSkeleton rows={4} columns={5} />}
      {result && (
        <Table.ScrollContainer minWidth={640}>
          <Table aria-label="Namespaces">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Namespace</Table.Th>
                <Table.Th>Enrolled</Table.Th>
                <Table.Th>Pods with sidecar</Table.Th>
                <Table.Th ta="right">Restart needed</Table.Th>
                <Table.Th ta="right">Actions</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {rows.map((ns) => (
                <Table.Tr key={ns.name}>
                  <Table.Td fw={500}>{ns.name}</Table.Td>
                  <Table.Td>
                    <Badge size="xs" variant="light" color={ns.enrolled ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.neutral}>
                      {ns.enrolled ? "Yes" : "No"}
                    </Badge>
                  </Table.Td>
                  <Table.Td className="tabular-nums">{ns.sidecarPods} of {ns.pods}</Table.Td>
                  <Table.Td ta="right" className="tabular-nums">{ns.restartRequiredPods}</Table.Td>
                  <Table.Td ta="right">
                    <Group gap={UI_SPACE.sm} justify="flex-end" wrap="wrap">
                      {ns.protected && <Badge size="xs" variant="outline" color={THEME_STATUS_COLOR.neutral}>Protected</Badge>}
                      {!ns.protected && !ns.enrolled && <AppButton compact onClick={() => setEnrolling(ns.name)}>Enroll</AppButton>}
                      {!ns.protected && ns.enrolled && <AppButton compact intent="subtle" onClick={() => void unenroll(ns.name)}>Unenroll</AppButton>}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
      {result?.success && rows.length === 0 && <Text size="sm" c="dimmed">No namespaces are visible to you on this cluster.</Text>}
      {enrolling && <EnrollDialog controller={controller} target={{ ...target, namespace: enrolling }} token={token} onClose={finish} />}
    </Stack>
  );
}
