"use client";

/**
 * Mesh namespaces view: validate, enroll with an explicit confirmation, and unenroll.
 */
import { useState } from "react";
import { Alert, Button, Checkbox, Group, Modal, Table, Text } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import type { MeshController } from "../controller/mesh.controller";
import type { MeshNamespace, MeshTarget, MeshValidation } from "../models/mesh.model";
import { useMeshRead } from "./mesh.data.view";

type Props = Readonly<{ controller: MeshController; target: MeshTarget; token: string }>;

function EnrollDialog({ controller, target, token, onClose }: Props & { readonly onClose: (error: string) => void }) {
  const { result } = useMeshRead(() => controller.validate(target, token), `validate:${target.namespace}`);
  const [confirmed, setConfirmed] = useState(false);
  const validation = result?.success ? (result.data as MeshValidation) : null;
  const enroll = async () => {
    const res = await controller.enroll(target, token);
    onClose(res.success ? "" : res.error.message);
  };
  return (
    <Modal opened title={`Enroll ${target.namespace}`} onClose={() => onClose("")}>
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      {validation?.findings.map((finding) => <Alert key={finding.message} title={finding.severity}>{finding.message}</Alert>)}
      <Checkbox my="sm" label={validation ? `Enroll ${target.namespace}. Its workloads must be restarted.` : "Checking the namespace"} checked={confirmed} disabled={!validation?.valid} onChange={(e) => setConfirmed(e.currentTarget.checked)} />
      <Button disabled={!confirmed || !validation?.valid} onClick={() => void enroll()}>Enroll namespace</Button>
    </Modal>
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
    <>
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      {error && <Alert role="alert" color="red">{error}</Alert>}
      <Table aria-label="Namespaces">
        <Table.Thead><Table.Tr>{["Namespace", "Enrolled", "Pods with sidecar", "Restart needed", ""].map((h) => <Table.Th key={h}>{h}</Table.Th>)}</Table.Tr></Table.Thead>
        <Table.Tbody>
          {rows.map((ns) => (
            <Table.Tr key={ns.name}>
              <Table.Td>{ns.name}</Table.Td>
              <Table.Td>{ns.enrolled ? "Yes" : "No"}</Table.Td>
              <Table.Td>{ns.sidecarPods} of {ns.pods}</Table.Td>
              <Table.Td>{ns.restartRequiredPods}</Table.Td>
              <Table.Td>
                <Group gap="xs">
                  {ns.protected && <Text size="xs">Protected</Text>}
                  {!ns.protected && !ns.enrolled && <Button size="xs" onClick={() => setEnrolling(ns.name)}>Enroll</Button>}
                  {!ns.protected && ns.enrolled && <Button size="xs" variant="light" onClick={() => void unenroll(ns.name)}>Unenroll</Button>}
                </Group>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      {enrolling && <EnrollDialog controller={controller} target={{ ...target, namespace: enrolling }} token={token} onClose={finish} />}
    </>
  );
}
