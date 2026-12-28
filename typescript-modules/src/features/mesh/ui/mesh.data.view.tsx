"use client";

/**
 * Mesh data view: loads one read and shows every field and list of the answer.
 */
import { useEffect, useState } from "react";
import { Alert, Loader, Table, Text } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import { cell, sections, type MeshRow } from "../models/mesh.model";

export type MeshLoader = () => Promise<Result<unknown, Error>>;

export function useMeshRead(load: MeshLoader, key: string) {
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

function Rows({ name, rows }: Readonly<{ name: string; rows: MeshRow[] }>) {
  if (rows.length === 0) return <Text size="sm">No {name}.</Text>;
  const columns = [...new Set(rows.flatMap((row) => Object.keys(row)))];
  return (
    <Table.ScrollContainer minWidth={640}>
      <Table aria-label={name}>
        <Table.Thead>
          <Table.Tr>{columns.map((column) => <Table.Th key={column}>{column}</Table.Th>)}</Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {rows.map((row, index) => (
            <Table.Tr key={index}>{columns.map((column) => <Table.Td key={column}>{column in row ? cell(row[column]) : ""}</Table.Td>)}</Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

export function MeshData({ load, id }: Readonly<{ load: MeshLoader; id: string }>) {
  const { result } = useMeshRead(load, id);
  if (!result) return <Loader size="sm" aria-label="Loading" />;
  if (!result.success) return <Alert role="alert" color="red">{result.error.message}</Alert>;
  const { fields, tables } = sections(result.data);
  return (
    <>
      {fields.map(([name, value]) => <Text key={name} size="sm"><b>{name}</b>: {value}</Text>)}
      {tables.map(([name, rows]) => <Rows key={name} name={name} rows={rows} />)}
    </>
  );
}
