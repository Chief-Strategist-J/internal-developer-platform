"use client";

import React, { useEffect, useMemo, useRef, useState } from "react";
import { NO_DOCKERFILE, NO_SOURCE, type Source } from "../features/deployment-orchestrator/models/deployment-orchestrator.model";
import { SourceControlHttpAdapter, type Branch, type Commit, type Repository } from "../features/source-control-integration/index";
import { DEPLOYMENT_HINTS } from "../features/deployment-orchestrator/models/deployment-orchestrator.descriptions";
import { LabelWithHint } from "../shared/ui/info-hint";
import { AppSelect } from "../shared/ui/inputs";
import { ServicePicker } from "./service-picker";

export function SourcePicker({ token, value, onChange }: { token: string; value: Source; onChange: (next: Source) => void }) {
  const api = useMemo(() => new SourceControlHttpAdapter(""), []);
  const [repos, setRepos] = useState<readonly Repository[]>([]);
  const [branches, setBranches] = useState<readonly Branch[]>([]);
  const [commits, setCommits] = useState<readonly Commit[]>([]);
  const latest = useRef(0);

  useEffect(() => {
    if (token) void api.repositories(token).then((r) => { if (r.success) setRepos(r.data); });
  }, [api, token]);

  const pickRepo = async (id: string) => {
    const ticket = ++latest.current;
    const repo = repos.find((r) => r.publicId === id);
    onChange(repo ? { ...NO_SOURCE, repositoryId: repo.publicId, owner: repo.owner, name: repo.name } : NO_SOURCE);
    setBranches([]);
    setCommits([]);
    if (!repo) return;
    const res = await api.branches(token, repo.publicId);
    if (ticket === latest.current && res.success) setBranches(res.data);
  };

  const pickBranch = async (ref: string) => {
    const ticket = ++latest.current;
    onChange({ ...value, ref, commitSha: "", ...NO_DOCKERFILE });
    setCommits([]);
    if (!ref) return;
    const res = await api.commits(token, value.repositoryId, ref);
    if (ticket !== latest.current || !res.success) return;
    setCommits(res.data.items);
    const sha = res.data.items[0]?.sha ?? "";
    onChange({ ...value, ref, commitSha: sha, ...NO_DOCKERFILE });
  };

  return (
    <>
      <AppSelect
        label={<LabelWithHint label="Repository" hint={DEPLOYMENT_HINTS.repository} />}
        description="Registered source repository evaluated for deployment."
        searchable
        clearable
        emptyMessage="No registered repositories found"
        placeholder={repos.length ? "Select a repository" : "Register one under Source Control"}
        data={repos.map((r) => ({ value: r.publicId, label: `${r.owner}/${r.name}` }))}
        value={value.repositoryId || null}
        onChange={(v) => void pickRepo(v ?? "")}
      />
      <AppSelect
        label={<LabelWithHint label="Branch" hint={DEPLOYMENT_HINTS.branch} />}
        description="Git branch monitored within the selected repository."
        searchable
        clearable
        emptyMessage="No branches available"
        placeholder={value.repositoryId ? "Select a branch" : "Select a repository first"}
        disabled={!value.repositoryId}
        data={branches.map((b) => b.name)}
        value={value.ref || null}
        onChange={(v) => void pickBranch(v ?? "")}
      />
      <AppSelect
        label={<LabelWithHint label="Commit" hint={DEPLOYMENT_HINTS.commit} />}
        description="Specific commit revision checked out for this deployment."
        searchable
        clearable
        emptyMessage="No commits available"
        placeholder={value.ref ? "Select a commit" : "Select a branch first"}
        disabled={!value.ref}
        data={commits.map((c) => ({ value: c.sha, label: `${c.sha.slice(0, 8)} ${c.message.split("\n")[0]!.slice(0, 60)}` }))}
        value={value.commitSha || null}
        onChange={(v) => onChange({ ...value, commitSha: v ?? "", ...NO_DOCKERFILE })}
      />
      <ServicePicker token={token} value={value} onChange={onChange} />
    </>
  );
}
