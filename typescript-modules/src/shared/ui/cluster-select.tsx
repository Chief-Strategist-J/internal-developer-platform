"use client";

/**
 * Cluster field of the deploy forms: every cluster the platform lists, with only the one it can deploy to selectable
 * (marked `platform` in the response) and preselected. The register form is supplied by the app shell and drawn at
 * provider level, so its submit never reaches a surrounding form.
 */
import React, { createContext, useContext, useEffect, useState } from "react";
import { Stack } from "@mantine/core";
import { listRows } from "../backend-lists";
import { CLUSTER_SELECT } from "../constants/system.constants";
import { UI_SPACE } from "../theme/theme";
import { authHeaders } from "../utils.live";
import { fetchAllPages } from "../utils.pages";
import { AppButton } from "./action-button";
import { AppSelect } from "./inputs";
import { useRefSession } from "./ref-input";

type ClusterForm = (props: { onClose: () => void; onDone: () => void }) => React.ReactNode;
interface ClusterRow { id: string; name: string; platform: boolean }

const OpenClusterForm = createContext<((onDone: () => void) => void) | null>(null);

export function ClusterFormProvider({ form, children }: Readonly<{ form: ClusterForm; children: React.ReactNode }>) {
  const [done, setDone] = useState<(() => void) | null>(null);
  return (
    <OpenClusterForm.Provider value={(onDone) => setDone(() => onDone)}>
      {children}
      {done && form({ onClose: () => setDone(null), onDone: done })}
    </OpenClusterForm.Provider>
  );
}

export function ClusterSelect({ value, onChange, required, disabled }: Readonly<{ value: string; onChange: (id: string) => void; required?: boolean; disabled?: boolean }>) {
  const { token, baseUrl, version, refresh } = useRefSession();
  const openForm = useContext(OpenClusterForm);
  const [rows, setRows] = useState<ClusterRow[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!token) { setRows([]); return; }
    let live = true;
    void fetchAllPages(`${baseUrl}${CLUSTER_SELECT.path}`, { headers: authHeaders(token), cache: "no-store" })
      .then(({ response, body }) => (response.ok ? listRows(body) : null))
      .catch(() => null)
      .then((found) => {
        if (!live) return;
        setFailed(found === null);
        setRows((found ?? []).map((r) => ({ id: String(r.id), name: String(r.name), platform: r.platform === true })));
      });
    return () => { live = false; };
  }, [token, baseUrl, version]);

  const platform = rows.find((r) => r.platform)?.id ?? "";
  useEffect(() => { if (platform && !value) onChange(platform); }, [platform, value]);

  return (
    <Stack gap={UI_SPACE.sm}>
      <AppSelect
        label={CLUSTER_SELECT.label}
        description={rows.length && !platform ? CLUSTER_SELECT.noTarget : CLUSTER_SELECT.hint}
        error={failed ? CLUSTER_SELECT.failed : undefined}
        searchable
        allowDeselect={false}
        required={required}
        disabled={disabled}
        nothingFoundMessage={CLUSTER_SELECT.empty}
        data={rows.map((r) => ({ value: r.id, label: r.platform ? r.name : `${r.name} (${CLUSTER_SELECT.unusable})`, disabled: !r.platform }))}
        value={value || null}
        onChange={(v) => onChange(v ?? "")}
      />
      {token && openForm && <AppButton intent="subtle" compact w="fit-content" disabled={disabled} onClick={() => openForm(refresh)}>{CLUSTER_SELECT.create}</AppButton>}
    </Stack>
  );
}
