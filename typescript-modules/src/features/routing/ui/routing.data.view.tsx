"use client";

/**
 * Routing data view: one read hook and a plain rendering of any answer.
 */
import { useEffect, useState } from "react";
import { Code, Modal, ScrollArea } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";

export function useRoutingRead(load: () => Promise<Result<unknown, Error>>, key: string) {
  const [result, setResult] = useState<Result<unknown, Error> | null>(null);
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let live = true;
    setResult(null);
    void load().then((next) => { if (live) setResult(next); });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the key names every input of load
  }, [key, turn]);
  return { result, reload: () => setTurn((n) => n + 1) };
}

export function RoutingDetail({ title, data, onClose }: Readonly<{ title: string; data: unknown; onClose: () => void }>) {
  return (
    <Modal opened size="xl" title={title} onClose={onClose} centered trapFocus closeOnEscape>
      <ScrollArea.Autosize mah={480}>
        <Code block>{JSON.stringify(data, null, 2)}</Code>
      </ScrollArea.Autosize>
    </Modal>
  );
}
