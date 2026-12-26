"use client";

/**
 * Mesh services view: pick a service, then read any of its panels.
 */
import { useState } from "react";
import { Alert, Select, Tabs } from "@mantine/core";
import type { MeshController } from "../controller/mesh.controller";
import { SERVICE_PANELS, type MeshService, type MeshTarget } from "../models/mesh.model";
import { MeshData, useMeshRead } from "./mesh.data.view";

export function MeshServices({ controller, target, token }: Readonly<{ controller: MeshController; target: MeshTarget; token: string }>) {
  const { result } = useMeshRead(() => controller.services(target, token), `services:${target.clusterId}`);
  const [serviceId, setServiceId] = useState<string | null>(null);
  const [active, setActive] = useState(SERVICE_PANELS[0]!.label);
  const services = result?.success ? (result.data as MeshService[]) : [];
  const panel = SERVICE_PANELS.find((p) => p.label === active)!;
  const chosen = { ...target, serviceId: serviceId ?? "" };
  return (
    <>
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      <Select label="Service" searchable value={serviceId} onChange={setServiceId} data={services.map((s) => ({ value: s.id, label: `${s.namespace} / ${s.name}` }))} />
      {serviceId && (
        <>
          <Tabs value={active} onChange={(value) => value && setActive(value)} my="sm">
            <Tabs.List>{SERVICE_PANELS.map((p) => <Tabs.Tab key={p.label} value={p.label}>{p.label}</Tabs.Tab>)}</Tabs.List>
          </Tabs>
          <MeshData id={`${serviceId}:${active}:${target.clusterId}:${target.minutes}`} load={() => controller.load(panel, chosen, token)} />
        </>
      )}
    </>
  );
}
