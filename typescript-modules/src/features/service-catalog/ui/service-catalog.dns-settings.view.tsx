"use client";

import React, { useState } from "react";
import { Alert, Group, SimpleGrid, Stack } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput } from "../../../shared/ui/inputs";
import { SectionHeader } from "../../../shared/ui/section-header";
import { ServiceCatalogController } from "../controller/service-catalog.controller";
import { DnsSettingsModel } from "../models/service-catalog.domains.model";
import { RegionInput } from "../../../shared/ui/inputs/region-input";

interface Props {
  settings: DnsSettingsModel | null;
  busy: boolean;
  controller: ServiceCatalogController;
  token: string;
}

export function DnsSettingsForm({ settings, busy, controller, token }: Props) {
  const [rate, setRate] = useState<number | string>(settings?.requestsPerSecond ?? "");
  const [region, setRegion] = useState(settings?.route53SigningRegion ?? "");
  const [after, setAfter] = useState<number | string>(settings?.reconcileAfterSeconds ?? "");
  const [batch, setBatch] = useState<number | string>(settings?.reconcileBatchSize ?? "");
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const body = { requestsPerSecond: Number(rate), route53SigningRegion: region.trim(), reconcileAfterSeconds: Number(after), reconcileBatchSize: Number(batch) };
    await controller.changeDomain({ method: "PUT", path: "/api/v1/dns-settings", body, version: settings?.version }, token);
  };
  return (
    <form onSubmit={submit}>
      <Stack gap={8}>
        <SectionHeader title="DNS settings" subtitle="Changed by a platform administrator" />
        {!settings && <Alert role="status" color="yellow">No DNS settings yet. DNS records cannot be changed until they are saved.</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8}>
          <AppNumberInput label="Provider requests per second" required min={1} value={rate} onChange={setRate} />
          <RegionInput cloud="aws" label="Route 53 signing region" description="AWS region used to sign requests" required value={region} onChange={(e) => setRegion(e.currentTarget.value)} />
          <AppNumberInput label="Recheck after (seconds)" description="Age of an unconfirmed change before it is checked" required min={1} value={after} onChange={setAfter} />
          <AppNumberInput label="Records per check" required min={1} value={batch} onChange={setBatch} />
        </SimpleGrid>
        <Group justify="flex-end">
          <AppButton type="submit" loading={busy} disabled={!token}>Save DNS settings</AppButton>
        </Group>
      </Stack>
    </form>
  );
}
