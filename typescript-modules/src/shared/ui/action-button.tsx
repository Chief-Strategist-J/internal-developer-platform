"use client";

import React, { useRef, useState } from "react";
import { ActionIcon, type ActionIconProps, Button, type ButtonProps, Group, Modal, Stack, Text } from "@mantine/core";
import { IconAlertCircle, IconCheck } from "@tabler/icons-react";

export type ActionLifecycle = "idle" | "loading" | "created" | "success" | "error";
export type ButtonIntent = "primary" | "secondary" | "danger" | "subtle" | "ghost";

const INTERACTIVE_TRANSITION_STYLE: React.CSSProperties = {
  transition:
    "background-color 150ms var(--ease-ui), border-color 150ms var(--ease-ui), color 150ms var(--ease-ui), transform 150ms var(--ease-ui)"
};

export interface AppButtonProps extends Omit<ButtonProps, "variant" | "color"> {
  readonly lifecycle?: ActionLifecycle;
  readonly loadingText?: string;
  readonly createdText?: string;
  readonly successText?: string;
  readonly errorText?: string;
  readonly intent?: ButtonIntent;
  readonly variant?: ButtonProps["variant"];
  readonly color?: ButtonProps["color"];
  readonly confirmMessage?: string;
  readonly confirmTitle?: string;
  readonly confirmLabel?: string;
  readonly cancelLabel?: string;
  readonly compact?: boolean;
  readonly onClick?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly onMouseLeave?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly onMouseDown?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly onMouseUp?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly type?: "button" | "submit" | "reset";
  readonly form?: string;
  readonly "aria-expanded"?: boolean;
  readonly "aria-pressed"?: boolean;
  readonly "aria-label"?: string;
}

function variantForIntent(intent: ButtonIntent | undefined, explicit: ButtonProps["variant"]): ButtonProps["variant"] {
  if (explicit !== undefined) return explicit;
  if (intent === "secondary") return "default";
  if (intent === "danger") return "light";
  if (intent === "subtle") return "light";
  if (intent === "ghost") return "subtle";
  return "filled";
}

function colorForState(
  lifecycle: ActionLifecycle | undefined,
  intent: ButtonIntent | undefined,
  explicit: ButtonProps["color"]
): ButtonProps["color"] {
  if (lifecycle === "error") return "red";
  if (lifecycle === "created" || lifecycle === "success") return "green";
  if (explicit !== undefined) return explicit;
  if (intent === "danger") return "red";
  return undefined;
}

function labelForState(
  children: React.ReactNode,
  lifecycle: ActionLifecycle | undefined,
  loadingText?: string,
  createdText?: string,
  successText?: string,
  errorText?: string
): React.ReactNode {
  if (lifecycle === "loading" && loadingText) return loadingText;
  if (lifecycle === "created" && createdText) return createdText;
  if (lifecycle === "success" && successText) return successText;
  if (lifecycle === "error" && errorText) return errorText;
  return children;
}

function iconForState(
  lifecycle: ActionLifecycle | undefined,
  explicit: React.ReactNode,
  compact: boolean | undefined
): React.ReactNode {
  const iconSize = compact ? 13 : 14;
  if (lifecycle === "created" || lifecycle === "success") return <IconCheck size={iconSize} aria-hidden="true" />;
  if (lifecycle === "error") return <IconAlertCircle size={iconSize} aria-hidden="true" />;
  return explicit;
}

function mergeButtonStyles(styles: ButtonProps["styles"]): ButtonProps["styles"] {
  if (typeof styles === "function") return styles;
  const current = (styles ?? {}) as Record<string, React.CSSProperties | undefined>;
  return {
    ...current,
    label: {
      fontWeight: 500,
      letterSpacing: "-0.005em",
      ...current.label
    }
  };
}

export function AppButton({
  lifecycle,
  loadingText,
  createdText,
  successText,
  errorText,
  intent,
  variant,
  color,
  confirmMessage,
  confirmTitle,
  confirmLabel,
  cancelLabel,
  compact,
  loading,
  leftSection,
  onClick,
  onMouseLeave,
  onMouseDown,
  onMouseUp,
  style,
  styles,
  fw,
  fz,
  px,
  children,
  ...rest
}: Readonly<AppButtonProps>) {
  const [pressed, setPressed] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const pendingFormRef = useRef<HTMLFormElement | null>(null);
  const isLoading = Boolean(loading || lifecycle === "loading");
  const isInteractive = !rest.disabled && !isLoading;
  const resolvedVariant = variantForIntent(intent, variant);

  const interactiveStyle: React.CSSProperties = {
    ...INTERACTIVE_TRANSITION_STYLE,
    transform: isInteractive && pressed ? "translateY(0.5px)" : undefined
  };

  const handleClick = (event: React.MouseEvent<HTMLButtonElement>) => {
    // The second click of a double click must not send the same request twice.
    if (event.detail > 1) {
      event.preventDefault();
      return;
    }
    if (confirmMessage) {
      event.preventDefault();
      pendingFormRef.current = event.currentTarget.form;
      setConfirmOpen(true);
      return;
    }
    onClick?.(event);
  };

  return (
    <>
      <Button
        {...rest}
        data-lifecycle={lifecycle ?? "idle"}
        size={rest.size ?? (compact ? "xs" : "sm")}
        radius={rest.radius ?? "xl"}
        fw={fw ?? 500}
        fz={fz ?? (compact ? "xs" : "sm")}
        px={px ?? (compact ? 8 : 16)}
        variant={resolvedVariant}
        color={colorForState(lifecycle, intent, color)}
        loading={isLoading}
        loaderProps={{ size: compact ? 12 : 14, ...rest.loaderProps }}
        leftSection={iconForState(lifecycle, leftSection, compact)}
        styles={mergeButtonStyles(styles)}
        style={style ? [interactiveStyle, style] : interactiveStyle}
        onMouseLeave={(event) => {
          setPressed(false);
          onMouseLeave?.(event);
        }}
        onMouseDown={(event) => {
          setPressed(true);
          onMouseDown?.(event);
        }}
        onMouseUp={(event) => {
          setPressed(false);
          onMouseUp?.(event);
        }}
        onClick={handleClick}
      >
        {labelForState(children, lifecycle, loadingText, createdText, successText, errorText)}
      </Button>
      {confirmMessage && (
        <Modal
          opened={confirmOpen}
          onClose={() => setConfirmOpen(false)}
          title={confirmTitle ?? "Confirm action"}
        >
          <Stack gap={16}>
            <Text size="sm">{confirmMessage}</Text>
            <Group justify="flex-end" gap={8} pt={8} wrap="wrap" style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={() => setConfirmOpen(false)}>
                {cancelLabel ?? "Cancel"}
              </AppButton>
              <AppButton
                intent={intent === "danger" ? "danger" : "primary"}
                color={color}
                onClick={(confirmEvent) => {
                  setConfirmOpen(false);
                  if (onClick) {
                    onClick(confirmEvent);
                  } else if (rest.type === "submit") {
                    pendingFormRef.current?.requestSubmit();
                  }
                }}
              >
                {confirmLabel ?? "Confirm"}
              </AppButton>
            </Group>
          </Stack>
        </Modal>
      )}
    </>
  );
}

export interface AppActionIconProps extends ActionIconProps {
  readonly compact?: boolean;
  readonly onClick?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly onMouseLeave?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly onMouseDown?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly onMouseUp?: (event: React.MouseEvent<HTMLButtonElement>) => void;
  readonly "aria-label": string;
}

export function AppActionIcon({
  compact,
  style,
  onMouseLeave,
  onMouseDown,
  onMouseUp,
  children,
  ...rest
}: Readonly<AppActionIconProps>) {
  const [pressed, setPressed] = useState(false);
  const isInteractive = !rest.disabled && !rest.loading;

  const interactiveStyle: React.CSSProperties = {
    ...INTERACTIVE_TRANSITION_STYLE,
    transform: isInteractive && pressed ? "translateY(0.5px)" : undefined
  };

  return (
    <ActionIcon
      {...rest}
      size={rest.size ?? (compact ? "sm" : "md")}
      radius={rest.radius ?? "xl"}
      style={style ? [interactiveStyle, style] : interactiveStyle}
      onMouseLeave={(event) => {
        setPressed(false);
        onMouseLeave?.(event);
      }}
      onMouseDown={(event) => {
        setPressed(true);
        onMouseDown?.(event);
      }}
      onMouseUp={(event) => {
        setPressed(false);
        onMouseUp?.(event);
      }}
    >
      {children}
    </ActionIcon>
  );
}
