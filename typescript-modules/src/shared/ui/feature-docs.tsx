"use client";

import React, { useEffect, useId, useState } from "react";
import { Code, Loader, Paper, ScrollArea, SegmentedControl, Stack, Text, useComputedColorScheme } from "@mantine/core";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

const DOCS = [
  { value: "failure-cases", label: "What can go wrong" },
  { value: "adr", label: "Design decisions" },
  { value: "business-logic", label: "Business rules" }
];

function Mermaid({ chart }: { chart: string }) {
  const id = `m${useId().replaceAll(":", "")}`;
  const scheme = useComputedColorScheme("light", { getInitialValueInEffect: true });
  const [svg, setSvg] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    void import("mermaid").then(async ({ default: mermaid }) => {
      mermaid.initialize({ startOnLoad: false, securityLevel: "strict", theme: scheme === "dark" ? "dark" : "neutral" });
      try {
        const out = await mermaid.render(id, chart);
        if (alive) setSvg(out.svg);
      } catch {
        if (alive) setSvg("");
      }
    });
    return () => { alive = false; };
  }, [chart, id, scheme]);

  if (svg === null) return <Loader size="xs" />;
  if (svg === "") return <Code block>{chart}</Code>;
  return <Paper my="sm" style={{ overflowX: "auto" }} dangerouslySetInnerHTML={{ __html: svg }} />;
}

export function FeatureDocs({ feature }: { feature: string }) {
  const [doc, setDoc] = useState("failure-cases");
  const [text, setText] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    setText(null);
    void fetch(`/feature-docs?feature=${feature}&doc=${doc}`).then(async (r) => { const body = r.ok ? await r.text() : ""; if (alive) setText(body); });
    return () => { alive = false; };
  }, [feature, doc]);

  return (
    <Stack>
      <SegmentedControl size="xs" w="fit-content" data={DOCS} value={doc} onChange={setDoc} />
      <Paper>
        {text === null && <Loader size="sm" />}
        {text === "" && <Text size="sm" c="dimmed">This document has not been written yet.</Text>}
        {text && (
          <ScrollArea.Autosize mah="calc(100vh - 260px)">
            <div className="doc">
              <Markdown
                remarkPlugins={[remarkGfm]}
                components={{
                  code: ({ className, children }) => className?.includes("language-mermaid") ? <Mermaid chart={String(children)} /> : <code className={className}>{children}</code>,
                  pre: ({ children }) => <>{React.isValidElement<{ className?: string }>(children) && children.props.className?.includes("language-mermaid") ? children : <pre>{children}</pre>}</>,
                  a: ({ href, children }) => href?.startsWith("http") ? <a href={href} target="_blank" rel="noreferrer">{children}</a> : <span>{children}</span>
                }}
              >{text}</Markdown>
            </div>
          </ScrollArea.Autosize>
        )}
      </Paper>
    </Stack>
  );
}
