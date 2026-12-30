"use client";

import { useMasterData } from "../../master-data";
import { AppAutocomplete, AppTagsInput, type AppTextInputProps } from "./fields";

type Change = { currentTarget: { value: string } };
export type RegionInputProps = Pick<AppTextInputProps, "label" | "description" | "required" | "disabled"> & {
  cloud?: "aws" | "gcp";
  /** Holds several regions in one comma-separated string, the form the callers already keep. */
  multiple?: boolean;
  value: string;
  onChange: (event: Change) => void;
};

/** A region picker fed by master data; typing a region that is not listed still works. */
export function RegionInput({ cloud, multiple, value, onChange, label, ...rest }: RegionInputProps) {
  const { values } = useMasterData();
  const data = [...new Set([...(cloud === "gcp" ? [] : values.awsRegions), ...(cloud === "aws" ? [] : values.gcpRegions)])];
  const emit = (next: string) => onChange({ currentTarget: { value: next } });
  if (multiple) {
    return <AppTagsInput {...rest} label={typeof label === "string" ? label.replace(/ \(comma.separated\)/i, "") : label} data={data} value={value.split(",").map((v) => v.trim()).filter(Boolean)} onChange={(list: string[]) => emit(list.join(","))} />;
  }
  return <AppAutocomplete clearable {...rest} label={label} data={data} value={value} onChange={emit} />;
}
