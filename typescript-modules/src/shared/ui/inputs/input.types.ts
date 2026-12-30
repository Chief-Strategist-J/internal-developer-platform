import type React from "react";

export type FieldStatus = "idle" | "valid" | "warning" | "error";

export interface FieldUxOptions {
  readonly searchable?: boolean;
  readonly clearable?: boolean;
  readonly onClear?: () => void;
  readonly loading?: boolean;
  readonly status?: FieldStatus;
  readonly statusMessage?: string;
  readonly hint?: string;
  readonly prefixText?: string;
  readonly suffixText?: string;
  readonly copyable?: boolean;
  readonly copyValue?: string;
  readonly showCount?: boolean;
  readonly maxLength?: number;
  readonly showStepper?: boolean;
  readonly step?: number;
  readonly dropdownMaxHeight?: number;
  readonly emptyMessage?: string;
  readonly allowCustomValue?: boolean;
  readonly debounceMs?: number;
  readonly onDebouncedChange?: (value: string) => void;
  readonly isSearch?: boolean;
  readonly icon?: React.ReactNode;
  readonly rightAction?: React.ReactNode;
  readonly fullWidth?: boolean;
  readonly compact?: boolean;
  readonly tooltip?: string;
  readonly showOptional?: boolean;
  readonly monospace?: boolean;
}

export const FIELD_UX_DEFAULTS = {
  size: "sm" as const,
  compactSize: "sm" as const,
  dropdownMaxHeight: 260,
  emptyMessage: "No matching options",
  requiredMessage: "This field is required",
  belowMinimumMessage: (min: number) => `Enter ${min} or more`,
  aboveMaximumMessage: (max: number) => `Enter ${max} or less`,
  fullWidth: true,
  searchable: true,
  showStepper: true
} as const;
