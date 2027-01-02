"use client";

import React, { useEffect, useState } from "react";
import {
  ActionIcon,
  type BoxProps,
  type ComboboxProps,
  CopyButton,
  Group,
  Loader,
  Text,
  type TextInputProps,
  Tooltip
} from "@mantine/core";
import {
  IconAlertCircle,
  IconAlertTriangle,
  IconCheck,
  IconCopy,
  IconInfoCircle,
  IconSearch,
  IconX
} from "@tabler/icons-react";
import { FIELD_UX_DEFAULTS, FieldStatus, FieldUxOptions } from "./input.types";

const FIELD_TRANSITION =
  "background-color 150ms var(--ease-ui), border-color 150ms var(--ease-ui), color 150ms var(--ease-ui)";

export const CENTRAL_COMBOBOX_PROPS: ComboboxProps = {
  zIndex: 500,
  shadow: "none",
  radius: "md",
  withinPortal: true,
  transitionProps: { transition: "pop", duration: 150 },
  styles: {
    dropdown: {
      border: "1px solid var(--border-subtle)"
    }
  }
};

export function resolveFieldSize(compact?: boolean): "xs" | "sm" {
  return compact ? FIELD_UX_DEFAULTS.compactSize : FIELD_UX_DEFAULTS.size;
}

export function resolveFieldWidth(fullWidth: boolean | undefined, w: BoxProps["w"]): BoxProps["w"] {
  if (w !== undefined) return w;
  return fullWidth === false ? undefined : "100%";
}

type FieldLabelProps = TextInputProps["labelProps"];
type FieldErrorProps = TextInputProps["errorProps"];

export function resolveFieldLabelProps(labelProps?: FieldLabelProps): FieldLabelProps {
  const existingStyle = labelProps?.style;
  return {
    fw: 500,
    fz: 12,
    c: "var(--text-primary)",
    ...labelProps,
    style: existingStyle
      ? [{ fontWeight: 500, lineHeight: 1.4, letterSpacing: "-0.005em" }, existingStyle]
      : { fontWeight: 500, lineHeight: 1.4, letterSpacing: "-0.005em" }
  };
}

export function resolveFieldErrorProps(errorProps?: FieldErrorProps): FieldErrorProps {
  const existingStyle = errorProps?.style;
  return {
    fz: 12,
    fw: 400,
    ...errorProps,
    style: existingStyle ? [{ lineHeight: 1.35 }, existingStyle] : { lineHeight: 1.35 }
  };
}

export function resolveMonoStyles<T>(monospace: boolean | undefined, styles: T): T {
  return resolveFieldStyles(monospace, styles, false);
}

export function resolveFieldStyles<T>(
  monospace: boolean | undefined,
  styles: T,
  isError: boolean | undefined
): T {
  if (typeof styles === "function") return styles;
  const current = (styles ?? {}) as Record<string, React.CSSProperties | undefined>;
  const inputBase: React.CSSProperties = {
    transition: FIELD_TRANSITION,
    ...(monospace
      ? {
          fontFamily: "var(--mantine-font-family-monospace)",
          fontVariantNumeric: "tabular-nums"
        }
      : undefined),
    ...(isError ? { borderColor: "var(--color-danger)" } : undefined)
  };
  return {
    ...current,
    input: { ...inputBase, ...current.input }
  } as T;
}

export function resolveToggleStyles<T>(
  styles: T,
  variant: "checkbox" | "switch"
): T {
  if (typeof styles === "function") return styles;
  const current = (styles ?? {}) as Record<string, React.CSSProperties | undefined>;
  const labelStyle: React.CSSProperties = {
    fontWeight: 500,
    fontSize: "12px",
    color: "var(--text-primary)",
    lineHeight: 1.4
  };
  const errorStyle: React.CSSProperties = {
    fontSize: "12px",
    fontWeight: 400,
    lineHeight: 1.35
  };
  if (variant === "switch") {
    return {
      ...current,
      track: { transition: FIELD_TRANSITION, ...current.track },
      thumb: {
        transition: "transform 150ms var(--ease-ui), background-color 150ms var(--ease-ui)",
        ...current.thumb
      },
      label: { ...labelStyle, ...current.label },
      error: { ...errorStyle, ...current.error }
    } as T;
  }
  return {
    ...current,
    input: { transition: FIELD_TRANSITION, ...current.input },
    label: { ...labelStyle, ...current.label },
    error: { ...errorStyle, ...current.error }
  } as T;
}

export function resolveSegmentedStyles<T>(styles: T): T {
  if (typeof styles === "function") return styles;
  const current = (styles ?? {}) as Record<string, React.CSSProperties | undefined>;
  return {
    ...current,
    root: { transition: FIELD_TRANSITION, ...current.root },
    indicator: {
      transition: "transform 150ms var(--ease-ui), width 150ms var(--ease-ui)",
      ...current.indicator
    },
    label: {
      fontWeight: 500,
      transition: "color 150ms var(--ease-ui)",
      ...current.label
    }
  } as T;
}

export function renderFieldLabel(
  label: React.ReactNode,
  opts: Readonly<Pick<FieldUxOptions, "showOptional" | "tooltip"> & { readonly required?: boolean }>
): React.ReactNode {
  if (label === undefined || label === null || label === false || label === "") return label;
  const showOptionalTag = Boolean(opts.showOptional && !opts.required);
  const hasTooltip = Boolean(opts.tooltip);
  if (!showOptionalTag && !hasTooltip) return label;
  return (
    <Group component="span" gap={8} wrap="nowrap" align="center" style={{ display: "inline-flex" }}>
      <Text component="span" fz={12} fw={500} c="var(--text-primary)" lh={1.4}>
        {label}
      </Text>
      {showOptionalTag && (
        <Text component="span" fz={11} c="dimmed" fw={400}>
          (optional)
        </Text>
      )}
      {hasTooltip && (
        <Tooltip label={opts.tooltip} withArrow multiline maw={260}>
          <ActionIcon
            variant="subtle"
            color="gray"
            size="xs"
            type="button"
            aria-label={opts.tooltip}
            onClick={(event: React.MouseEvent<HTMLButtonElement>) => event.preventDefault()}
          >
            <IconInfoCircle size={14} aria-hidden="true" />
          </ActionIcon>
        </Tooltip>
      )}
    </Group>
  );
}

type FieldElement = HTMLInputElement | HTMLTextAreaElement;

/** Says next to the field why it cannot be submitted: once the user leaves it, or when the browser rejects the form. */
export function useFieldCheck<E extends FieldElement>(
  value: unknown,
  props: Readonly<{ required?: boolean; onBlur?: React.FocusEventHandler<E>; onInvalid?: React.FormEventHandler<E> }>,
  /** Takes the text without its leading and trailing spaces when the user leaves the field. */
  onTrim?: (trimmed: string) => void
) {
  const [message, setMessage] = useState<string>();
  const text = value === undefined ? undefined : String(value ?? "");
  useEffect(() => setMessage(undefined), [text]);
  const describe = (field: E) => {
    const { valueMissing, patternMismatch } = field.validity;
    return valueMissing || (patternMismatch && !field.value.trim()) ? FIELD_UX_DEFAULTS.requiredMessage : (patternMismatch && field.title) || field.validationMessage;
  };
  return {
    message,
    handlers: {
      onBlur: (event: React.FocusEvent<E>) => {
        props.onBlur?.(event);
        const field = event.currentTarget;
        const trimmed = field.value.trim();
        // A required field holding only spaces keeps them, so the message below stays on it.
        if (onTrim && field.type !== "password" && trimmed !== field.value && (trimmed || !props.required)) onTrim(trimmed);
        if (props.required && text !== undefined && text.trim() === "") setMessage(FIELD_UX_DEFAULTS.requiredMessage);
        else if (field.value && field.willValidate && !field.validity.valid) setMessage(describe(field));
      },
      onInvalid: (event: React.FormEvent<E>) => {
        props.onInvalid?.(event);
        event.preventDefault();
        const field = event.currentTarget;
        setMessage(describe(field));
        if (field.form?.querySelector("input:invalid, textarea:invalid") === field) field.focus();
      }
    }
  };
}

export function hasFieldError(error?: React.ReactNode): boolean {
  return error !== undefined && error !== null && error !== false && error !== "";
}

export function renderFieldError(
  error?: React.ReactNode,
  status?: FieldStatus,
  statusMessage?: string
): React.ReactNode {
  if (error === true) return true;
  const resolved =
    error !== undefined && error !== null && error !== false && error !== ""
      ? error
      : status === "error" && statusMessage
        ? statusMessage
        : undefined;
  if (resolved === undefined) return status === "error" ? true : undefined;
  return (
    <Group component="span" gap={8} wrap="nowrap" align="center" role="alert" style={{ display: "inline-flex" }}>
      <IconAlertCircle size={15} color="var(--color-danger)" aria-hidden="true" style={{ flexShrink: 0 }} />
      <Text component="span" fz={12} fw={400} c="var(--color-danger)" lh={1.35}>
        {resolved}
      </Text>
    </Group>
  );
}

export function resolveLeftSection(
  leftSection: React.ReactNode | undefined,
  opts: Readonly<Pick<FieldUxOptions, "isSearch" | "icon" | "prefixText">>
): React.ReactNode {
  if (leftSection !== undefined) return leftSection;
  if (opts.icon) return opts.icon;
  if (opts.isSearch) return <IconSearch size={15} aria-hidden="true" />;
  if (opts.prefixText) {
    return (
      <Text fz={12} fw={500} c="dimmed" px={8} style={{ whiteSpace: "nowrap", userSelect: "none" }}>
        {opts.prefixText}
      </Text>
    );
  }
  return undefined;
}

function StatusGlyph({ status }: { readonly status?: FieldStatus }) {
  if (status === "valid") return <IconCheck size={14} color="var(--color-success)" aria-hidden="true" />;
  if (status === "warning") return <IconAlertTriangle size={14} color="var(--color-warning)" aria-hidden="true" />;
  if (status === "error") return <IconAlertCircle size={14} color="var(--color-danger)" aria-hidden="true" />;
  return null;
}

export type RightSectionOptions = Readonly<
  Pick<
    FieldUxOptions,
    "loading" | "status" | "clearable" | "onClear" | "copyable" | "copyValue" | "suffixText" | "rightAction" | "isSearch"
  > & { readonly hasError?: boolean }
>;

function effectiveRightStatus(status: FieldStatus | undefined, hasError: boolean | undefined): FieldStatus | undefined {
  if (status && status !== "idle") return status;
  if (hasError) return "error";
  return status;
}

export function resolveRightSection(
  rightSection: React.ReactNode | undefined,
  hasValue: boolean,
  opts: RightSectionOptions
): React.ReactNode {
  if (rightSection !== undefined) return rightSection;
  const items: React.ReactNode[] = [];
  const resolvedStatus = effectiveRightStatus(opts.status, opts.hasError);
  const showErrorWithoutOverride = !(resolvedStatus === "error" && opts.rightAction && (!opts.status || opts.status === "idle"));
  if (opts.loading) items.push(<Loader key="loading" size={14} aria-label="Loading" />);
  if (!opts.loading && resolvedStatus && resolvedStatus !== "idle" && showErrorWithoutOverride) {
    items.push(<StatusGlyph key="status" status={resolvedStatus} />);
  }
  if (opts.suffixText) {
    items.push(
      <Text key="suffix" fz={12} fw={500} c="dimmed" style={{ whiteSpace: "nowrap", userSelect: "none" }}>
        {opts.suffixText}
      </Text>
    );
  }
  if ((opts.clearable || opts.isSearch) && hasValue && opts.onClear) {
    items.push(
      <ActionIcon
        key="clear"
        size="xs"
        radius="sm"
        variant="subtle"
        color="gray"
        aria-label="Clear value"
        onClick={opts.onClear}
      >
        <IconX size={14} aria-hidden="true" />
      </ActionIcon>
    );
  }
  if (opts.copyable && opts.copyValue) {
    items.push(
      <CopyButton key="copy" value={opts.copyValue}>
        {({ copied, copy }) => (
          <Tooltip label={copied ? "Copied" : "Copy"} withArrow>
            <ActionIcon
              size="xs"
              radius="sm"
              variant="subtle"
              color={copied ? "green" : "gray"}
              aria-label={copied ? "Copied" : "Copy value"}
              onClick={copy}
            >
              {copied ? <IconCheck size={14} aria-hidden="true" /> : <IconCopy size={14} aria-hidden="true" />}
            </ActionIcon>
          </Tooltip>
        )}
      </CopyButton>
    );
  }
  if (opts.rightAction) items.push(<React.Fragment key="action">{opts.rightAction}</React.Fragment>);
  if (items.length === 0) return undefined;
  return (
    <Group gap={8} wrap="nowrap" pr={8}>
      {items}
    </Group>
  );
}

export function resolveRightSectionWidth(
  explicitWidth: number | string | undefined,
  rightSection: React.ReactNode | undefined,
  hasValue: boolean,
  opts: RightSectionOptions
): number | string | undefined {
  if (explicitWidth !== undefined) return explicitWidth;
  if (rightSection !== undefined) return undefined;
  const resolvedStatus = effectiveRightStatus(opts.status, opts.hasError);
  const showStatus = Boolean(
    !opts.loading &&
      resolvedStatus &&
      resolvedStatus !== "idle" &&
      !(resolvedStatus === "error" && opts.rightAction && (!opts.status || opts.status === "idle"))
  );
  const iconCount =
    (opts.loading ? 1 : 0) +
    (showStatus ? 1 : 0) +
    ((opts.clearable || opts.isSearch) && hasValue && opts.onClear ? 1 : 0) +
    (opts.copyable && opts.copyValue ? 1 : 0) +
    (opts.rightAction ? 1 : 0);
  const suffixWidth = opts.suffixText ? Math.max(24, opts.suffixText.length * 7 + 8) : 0;
  if (iconCount <= 1 && !opts.suffixText) return undefined;
  const gaps = Math.max(0, iconCount + (opts.suffixText ? 1 : 0) - 1) * 8;
  return iconCount * 22 + suffixWidth + gaps + 16;
}

export function useDebouncedCallback(
  value: string,
  debounceMs: number | undefined,
  onDebouncedChange: ((next: string) => void) | undefined
): void {
  useEffect(() => {
    if (!onDebouncedChange || !debounceMs || debounceMs <= 0) return;
    const timer = window.setTimeout(() => onDebouncedChange(value), debounceMs);
    return () => window.clearTimeout(timer);
  }, [value, debounceMs, onDebouncedChange]);
}

export function FieldMetaFooter({
  hint,
  status,
  statusMessage,
  showCount,
  valueLength,
  maxLength
}: {
  readonly hint?: string;
  readonly status?: FieldStatus;
  readonly statusMessage?: string;
  readonly showCount?: boolean;
  readonly valueLength?: number;
  readonly maxLength?: number;
}) {
  const showHint = Boolean(hint || statusMessage);
  const showCounter = Boolean(showCount && typeof valueLength === "number");
  if (!showHint && !showCounter) return null;
  const color =
    status === "error"
      ? "var(--color-danger)"
      : status === "warning"
        ? "var(--color-warning)"
        : status === "valid"
          ? "var(--color-success)"
          : "dimmed";
  const statusIcon =
    statusMessage && status === "valid" ? (
      <IconCheck size={14} color="var(--color-success)" aria-hidden="true" style={{ flexShrink: 0 }} />
    ) : statusMessage && status === "warning" ? (
      <IconAlertTriangle size={14} color="var(--color-warning)" aria-hidden="true" style={{ flexShrink: 0 }} />
    ) : statusMessage && status === "error" ? (
      <IconAlertCircle size={14} color="var(--color-danger)" aria-hidden="true" style={{ flexShrink: 0 }} />
    ) : null;
  const counterColor =
    maxLength && typeof valueLength === "number"
      ? valueLength >= maxLength
        ? "var(--color-danger)"
        : valueLength >= maxLength * 0.9
          ? "var(--color-warning)"
          : "dimmed"
      : "dimmed";
  return (
    <Group justify="space-between" gap={8} mt={8} wrap="nowrap">
      {showHint && (
        <Group gap={8} wrap="nowrap" align="center" style={{ minWidth: 0 }}>
          {statusIcon}
          <Text fz={11} c={statusMessage ? color : "dimmed"} lh={1.35}>
            {statusMessage ?? hint}
          </Text>
        </Group>
      )}
      {showCounter && (
        <Text
          fz={11}
          c={counterColor}
          className="tabular-nums"
          style={{ whiteSpace: "nowrap", marginLeft: "auto", fontVariantNumeric: "tabular-nums" }}
        >
          {maxLength ? `${valueLength}/${maxLength}` : String(valueLength)}
        </Text>
      )}
    </Group>
  );
}
