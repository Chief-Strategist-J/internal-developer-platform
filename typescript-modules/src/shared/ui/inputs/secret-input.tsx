"use client";

import { Box, PasswordInput, type PasswordInputProps } from "@mantine/core";
import {
  FieldMetaFooter,
  hasFieldError,
  renderFieldError,
  renderFieldLabel,
  resolveFieldErrorProps,
  resolveFieldLabelProps,
  resolveFieldSize,
  resolveFieldStyles,
  resolveFieldWidth,
  resolveLeftSection,
  useFieldCheck
} from "./field-chrome";
import { FieldUxOptions } from "./input.types";

export type AppSecretInputProps = PasswordInputProps &
  Pick<
    FieldUxOptions,
    "hint" | "status" | "statusMessage" | "icon" | "fullWidth" | "compact" | "tooltip" | "showOptional" | "monospace"
  >;

export function AppSecretInput({
  hint,
  status,
  statusMessage,
  icon,
  fullWidth,
  compact,
  tooltip,
  showOptional,
  monospace,
  label,
  leftSection,
  styles,
  labelProps,
  errorProps,
  w,
  error,
  ...rest
}: Readonly<AppSecretInputProps>) {
  const check = useFieldCheck(rest.value, rest);
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <PasswordInput
        {...rest}
        {...check.handlers}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        leftSection={resolveLeftSection(leftSection, { icon })}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}
