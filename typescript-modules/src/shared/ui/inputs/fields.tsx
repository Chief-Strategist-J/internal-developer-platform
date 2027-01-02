"use client";

import React, { useEffect, useRef } from "react";
import {
  ActionIcon,
  Autocomplete,
  type AutocompleteProps,
  Box,
  Checkbox,
  type CheckboxGroupProps,
  type CheckboxProps,
  JsonInput,
  type JsonInputProps,
  NumberInput,
  type NumberInputProps,
  SegmentedControl,
  type SegmentedControlProps,
  Select,
  type SelectProps,
  Switch,
  type SwitchProps,
  TagsInput,
  type TagsInputProps,
  Textarea,
  type TextareaProps,
  TextInput,
  type TextInputProps
} from "@mantine/core";
import { IconChevronDown, IconChevronUp } from "@tabler/icons-react";
import {
  CENTRAL_COMBOBOX_PROPS,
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
  resolveRightSection,
  resolveRightSectionWidth,
  resolveSegmentedStyles,
  resolveToggleStyles,
  useDebouncedCallback,
  useFieldCheck
} from "./field-chrome";
import { FIELD_UX_DEFAULTS, FieldUxOptions } from "./input.types";

export type AppTextInputProps = TextInputProps & FieldUxOptions;

export function AppTextInput(props: Readonly<AppTextInputProps>) {
  const {
    searchable: _searchable,
    clearable,
    onClear,
    loading,
    status,
    statusMessage,
    hint,
    prefixText,
    suffixText,
    copyable,
    copyValue,
    showCount,
    maxLength,
    showStepper: _showStepper,
    step: _step,
    dropdownMaxHeight: _dropdownMaxHeight,
    emptyMessage: _emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs,
    onDebouncedChange,
    isSearch,
    icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    leftSection,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    w,
    error,
    ...rest
  } = props;

  const textValue = typeof value === "string" ? value : value === undefined || value === null ? "" : String(value);
  useDebouncedCallback(textValue, debounceMs, onDebouncedChange);
  const check = useFieldCheck(value, rest, (next) => onChange?.({ currentTarget: { value: next }, target: { value: next } } as React.ChangeEvent<HTMLInputElement>));
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));

  const handleClear = () => {
    if (onClear) {
      onClear();
      return;
    }
    if (onChange) {
      const synthetic = { currentTarget: { value: "" }, target: { value: "" } } as React.ChangeEvent<HTMLInputElement>;
      onChange(synthetic);
    }
  };

  const rightOpts = {
    loading,
    status,
    hasError,
    clearable,
    onClear: handleClear,
    copyable,
    copyValue: copyValue ?? textValue,
    suffixText,
    rightAction,
    isSearch
  } as const;

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <TextInput
        {...rest}
        {...check.handlers}
        pattern={rest.pattern ?? (rest.required ? ".*\\S.*" : undefined)}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        value={value}
        maxLength={maxLength}
        onChange={onChange}
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        leftSection={resolveLeftSection(leftSection, { isSearch, icon, prefixText })}
        rightSection={resolveRightSection(rightSection, textValue.length > 0, rightOpts)}
        rightSectionWidth={resolveRightSectionWidth(rightSectionWidth, rightSection, textValue.length > 0, rightOpts)}
      />
      <FieldMetaFooter
        hint={hint}
        status={status}
        statusMessage={hasRenderedError ? undefined : statusMessage}
        showCount={showCount}
        valueLength={textValue.length}
        maxLength={maxLength}
      />
    </Box>
  );
}

export type AppSelectProps = SelectProps & FieldUxOptions;

export function AppSelect(props: Readonly<AppSelectProps>) {
  const {
    searchable = FIELD_UX_DEFAULTS.searchable,
    clearable,
    onClear,
    loading,
    status,
    statusMessage,
    hint,
    prefixText,
    suffixText,
    copyable,
    copyValue,
    showCount: _showCount,
    maxLength: _maxLength,
    showStepper: _showStepper,
    step: _step,
    dropdownMaxHeight = FIELD_UX_DEFAULTS.dropdownMaxHeight,
    emptyMessage = FIELD_UX_DEFAULTS.emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs: _debounceMs,
    onDebouncedChange: _onDebouncedChange,
    isSearch,
    icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    leftSection,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    w,
    error,
    comboboxProps,
    ...rest
  } = props;

  const strValue = typeof value === "string" ? value : "";
  const check = useFieldCheck(value, rest);
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  const useCustomRight = Boolean(loading || (status && status !== "idle") || hasError || copyable || suffixText || rightAction);
  const rightOpts = {
    loading,
    status,
    hasError,
    clearable: false,
    copyable,
    copyValue: copyValue ?? strValue,
    suffixText,
    rightAction
  } as const;

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <Select
        {...rest}
        {...check.handlers}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        searchable={searchable}
        clearable={clearable}
        maxDropdownHeight={rest.maxDropdownHeight ?? dropdownMaxHeight}
        nothingFoundMessage={rest.nothingFoundMessage ?? emptyMessage}
        value={value}
        onChange={(next, option) => {
          onChange?.(next, option);
          if (next === null) onClear?.();
        }}
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        leftSection={resolveLeftSection(leftSection, { isSearch, icon, prefixText })}
        rightSection={useCustomRight ? resolveRightSection(rightSection, Boolean(strValue), rightOpts) : rightSection}
        rightSectionWidth={
          useCustomRight
            ? resolveRightSectionWidth(rightSectionWidth, rightSection, Boolean(strValue), rightOpts)
            : rightSectionWidth
        }
        comboboxProps={{ ...CENTRAL_COMBOBOX_PROPS, ...comboboxProps }}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppAutocompleteProps = AutocompleteProps & FieldUxOptions;

export function AppAutocomplete(props: Readonly<AppAutocompleteProps>) {
  const {
    searchable: _searchable,
    clearable = true,
    onClear,
    loading,
    status,
    statusMessage,
    hint,
    prefixText,
    suffixText,
    copyable,
    copyValue,
    showCount: _showCount,
    maxLength,
    showStepper: _showStepper,
    step: _step,
    dropdownMaxHeight = FIELD_UX_DEFAULTS.dropdownMaxHeight,
    emptyMessage: _emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs,
    onDebouncedChange,
    isSearch,
    icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    leftSection,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    w,
    error,
    comboboxProps,
    ...rest
  } = props;

  const strValue = typeof value === "string" ? value : "";
  useDebouncedCallback(strValue, debounceMs, onDebouncedChange);
  const check = useFieldCheck(value, rest, onChange);
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));

  const handleClear = () => {
    onChange?.("");
    onClear?.();
  };

  const rightOpts = {
    loading,
    status,
    hasError,
    clearable,
    onClear: handleClear,
    copyable,
    copyValue: copyValue ?? strValue,
    suffixText,
    rightAction,
    isSearch
  } as const;

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <Autocomplete
        {...rest}
        {...check.handlers}
        pattern={rest.pattern ?? (rest.required ? ".*\\S.*" : undefined)}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        maxDropdownHeight={rest.maxDropdownHeight ?? dropdownMaxHeight}
        maxLength={maxLength}
        value={value}
        onChange={onChange}
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        leftSection={resolveLeftSection(leftSection, { isSearch, icon, prefixText })}
        rightSection={resolveRightSection(rightSection, strValue.length > 0, rightOpts)}
        rightSectionWidth={resolveRightSectionWidth(rightSectionWidth, rightSection, strValue.length > 0, rightOpts)}
        comboboxProps={{ ...CENTRAL_COMBOBOX_PROPS, ...comboboxProps }}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppNumberInputProps = NumberInputProps & FieldUxOptions;

export function AppNumberInput(props: Readonly<AppNumberInputProps>) {
  const {
    searchable: _searchable,
    clearable,
    onClear,
    loading,
    status,
    statusMessage,
    hint,
    prefixText,
    suffixText,
    copyable: _copyable,
    copyValue: _copyValue,
    showCount: _showCount,
    maxLength: _maxLength,
    showStepper = FIELD_UX_DEFAULTS.showStepper,
    step = 1,
    dropdownMaxHeight: _dropdownMaxHeight,
    emptyMessage: _emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs: _debounceMs,
    onDebouncedChange: _onDebouncedChange,
    isSearch: _isSearch,
    icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    min,
    max,
    allowDecimal,
    clampBehavior = "none",
    leftSection,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    w,
    error,
    ...rest
  } = props;

  const numericValue = typeof value === "number" ? value : value === "" || value === undefined ? undefined : Number(value);
  const hasNumericValue = numericValue !== undefined && !Number.isNaN(numericValue);
  const check = useFieldCheck(value, rest);
  // Out-of-range input stays on screen and is refused, instead of being silently clamped.
  const rangeMessage = !hasNumericValue
    ? undefined
    : min !== undefined && numericValue < min
      ? FIELD_UX_DEFAULTS.belowMinimumMessage(min)
      : max !== undefined && numericValue > max
        ? FIELD_UX_DEFAULTS.aboveMaximumMessage(max)
        : undefined;
  const inputRef = useRef<HTMLInputElement>(null);
  useEffect(() => inputRef.current?.setCustomValidity(rangeMessage ?? ""), [rangeMessage]);
  const shownError = hasFieldError(error) ? error : (rangeMessage ?? check.message);
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  const effectiveSize = rest.size ?? resolveFieldSize(compact);
  const stepBtnH = 17;
  const stepBtnW = 28;
  const stepperTotalH = stepBtnH * 2;
  const chevronSize = 12;

  const bump = (delta: number) => {
    const base = hasNumericValue ? numericValue : (min ?? 0);
    const nextRaw = base + delta;
    const clampedMin = min !== undefined ? Math.max(min, nextRaw) : nextRaw;
    const clamped = max !== undefined ? Math.min(max, clampedMin) : clampedMin;
    const rounded = allowDecimal ? Math.round(clamped * 1000) / 1000 : Math.round(clamped);
    onChange?.(rounded);
  };

  const stepper = showStepper ? (
    <Box
      style={{
        display: "flex",
        flexDirection: "column",
        height: stepperTotalH,
        width: stepBtnW,
        borderLeft: "1px solid var(--border-subtle)",
        borderTopRightRadius: "calc(var(--mantine-radius-sm) - 1px)",
        borderBottomRightRadius: "calc(var(--mantine-radius-sm) - 1px)",
        overflow: "hidden",
        flexShrink: 0
      }}
    >
      <ActionIcon
        size={stepBtnH}
        h={stepBtnH}
        mih={stepBtnH}
        w={stepBtnW}
        miw={stepBtnW}
        radius={0}
        variant="subtle"
        color="gray"
        aria-label="Increase value"
        disabled={rest.disabled || (max !== undefined && hasNumericValue && numericValue >= max)}
        onClick={() => bump(step)}
        style={{
          borderBottom: "1px solid var(--border-subtle)",
          transition: "background-color 150ms var(--ease-ui), color 150ms var(--ease-ui)"
        }}
      >
        <IconChevronUp size={chevronSize} aria-hidden="true" />
      </ActionIcon>
      <ActionIcon
        size={stepBtnH}
        h={stepBtnH}
        mih={stepBtnH}
        w={stepBtnW}
        miw={stepBtnW}
        radius={0}
        variant="subtle"
        color="gray"
        aria-label="Decrease value"
        disabled={rest.disabled || (min !== undefined && hasNumericValue && numericValue <= min)}
        onClick={() => bump(-step)}
        style={{
          transition: "background-color 150ms var(--ease-ui), color 150ms var(--ease-ui)"
        }}
      >
        <IconChevronDown size={chevronSize} aria-hidden="true" />
      </ActionIcon>
    </Box>
  ) : undefined;

  const chromeOpts = {
    loading,
    status,
    hasError,
    clearable,
    onClear: () => {
      onChange?.("");
      onClear?.();
    },
    suffixText,
    rightAction
  } as const;

  const chrome = resolveRightSection(undefined, hasNumericValue, chromeOpts);
  const resolvedRightSection =
    rightSection !== undefined
      ? rightSection
      : showStepper
        ? chrome
          ? (
            <Box style={{ display: "inline-flex", alignItems: "center", height: "100%" }}>
              {chrome}
              {stepper}
            </Box>
          )
          : stepper
        : chrome;

  const computedChromeWidth = resolveRightSectionWidth(undefined, undefined, hasNumericValue, chromeOpts);
  const chromeWidthNum = typeof computedChromeWidth === "number" ? computedChromeWidth : chrome ? 30 : 0;
  const resolvedRightSectionWidth =
    rightSectionWidth ??
    (rightSection !== undefined
      ? undefined
      : showStepper
        ? chrome
          ? chromeWidthNum + stepBtnW
          : stepBtnW
        : computedChromeWidth);

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <NumberInput
        {...rest}
        {...check.handlers}
        ref={inputRef}
        clampBehavior={clampBehavior}
        w="100%"
        size={effectiveSize}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        min={min}
        max={max}
        step={step}
        allowDecimal={allowDecimal}
        value={value}
        onChange={onChange}
        hideControls
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        leftSection={resolveLeftSection(leftSection, { icon, prefixText })}
        rightSection={resolvedRightSection}
        rightSectionWidth={resolvedRightSectionWidth}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppTagsInputProps = TagsInputProps & FieldUxOptions;

export function AppTagsInput(props: Readonly<AppTagsInputProps>) {
  const {
    searchable: _searchable,
    clearable = true,
    onClear,
    loading,
    status,
    statusMessage,
    hint,
    prefixText,
    suffixText,
    copyable: _copyable,
    copyValue: _copyValue,
    showCount: _showCount,
    maxLength: _maxLength,
    showStepper: _showStepper,
    step: _step,
    dropdownMaxHeight = FIELD_UX_DEFAULTS.dropdownMaxHeight,
    emptyMessage: _emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs: _debounceMs,
    onDebouncedChange: _onDebouncedChange,
    isSearch,
    icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    leftSection,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    w,
    error,
    comboboxProps,
    ...rest
  } = props;

  const hasTags = Array.isArray(value) && value.length > 0;
  const check = useFieldCheck(value, rest);
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  const useCustomRight = Boolean(loading || (status && status !== "idle") || hasError || suffixText || rightAction);
  const rightOpts = {
    loading,
    status,
    hasError,
    clearable: false,
    suffixText,
    rightAction
  } as const;

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <TagsInput
        {...rest}
        {...check.handlers}
        // The text box is empty once a tag is chosen, so it is required only while there is none.
        required={rest.required && !hasTags}
        withAsterisk={rest.withAsterisk ?? rest.required}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        clearable={clearable}
        maxDropdownHeight={rest.maxDropdownHeight ?? dropdownMaxHeight}
        value={value}
        onChange={(next) => {
          onChange?.(next);
          if (next.length === 0) onClear?.();
        }}
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        leftSection={resolveLeftSection(leftSection, { isSearch, icon, prefixText })}
        rightSection={useCustomRight ? resolveRightSection(rightSection, hasTags, rightOpts) : rightSection}
        rightSectionWidth={
          useCustomRight
            ? resolveRightSectionWidth(rightSectionWidth, rightSection, hasTags, rightOpts)
            : rightSectionWidth
        }
        comboboxProps={{ ...CENTRAL_COMBOBOX_PROPS, ...comboboxProps }}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppTextareaProps = TextareaProps & FieldUxOptions;

export function AppTextarea(props: Readonly<AppTextareaProps>) {
  const {
    searchable: _searchable,
    clearable,
    onClear,
    loading: _loading,
    status,
    statusMessage,
    hint,
    prefixText: _prefixText,
    suffixText: _suffixText,
    copyable,
    copyValue,
    showCount,
    maxLength,
    showStepper: _showStepper,
    step: _step,
    dropdownMaxHeight: _dropdownMaxHeight,
    emptyMessage: _emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs,
    onDebouncedChange,
    isSearch: _isSearch,
    icon: _icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    w,
    error,
    ...rest
  } = props;

  const textValue = typeof value === "string" ? value : "";
  useDebouncedCallback(textValue, debounceMs, onDebouncedChange);
  const check = useFieldCheck(value, rest);
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));

  const handleClear = () => {
    if (onClear) {
      onClear();
      return;
    }
    if (onChange) {
      const synthetic = { currentTarget: { value: "" }, target: { value: "" } } as React.ChangeEvent<HTMLTextAreaElement>;
      onChange(synthetic);
    }
  };

  const rightOpts = {
    status,
    hasError,
    clearable,
    onClear: handleClear,
    copyable,
    copyValue: copyValue ?? textValue,
    rightAction
  } as const;

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <Textarea
        {...rest}
        {...check.handlers}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        maxLength={maxLength}
        value={value}
        onChange={onChange}
        error={renderFieldError(shownError, status, statusMessage)}
        styles={resolveFieldStyles(monospace, styles, isError)}
        rightSection={resolveRightSection(rightSection, textValue.length > 0, rightOpts)}
        rightSectionWidth={resolveRightSectionWidth(rightSectionWidth, rightSection, textValue.length > 0, rightOpts)}
      />
      <FieldMetaFooter
        hint={hint}
        status={status}
        statusMessage={hasRenderedError ? undefined : statusMessage}
        showCount={showCount}
        valueLength={textValue.length}
        maxLength={maxLength}
      />
    </Box>
  );
}

export type AppJsonInputProps = JsonInputProps & FieldUxOptions;

export function AppJsonInput(props: Readonly<AppJsonInputProps>) {
  const {
    searchable: _searchable,
    clearable,
    onClear,
    loading: _loading,
    status,
    statusMessage,
    hint,
    prefixText: _prefixText,
    suffixText: _suffixText,
    copyable,
    copyValue,
    showCount,
    maxLength: _maxLength,
    showStepper: _showStepper,
    step: _step,
    dropdownMaxHeight: _dropdownMaxHeight,
    emptyMessage: _emptyMessage,
    allowCustomValue: _allowCustomValue,
    debounceMs: _debounceMs,
    onDebouncedChange: _onDebouncedChange,
    isSearch: _isSearch,
    icon: _icon,
    rightAction,
    fullWidth,
    compact,
    tooltip,
    showOptional,
    monospace,
    label,
    value,
    onChange,
    rightSection,
    rightSectionWidth,
    styles,
    labelProps,
    errorProps,
    validationError,
    w,
    error,
    ...rest
  } = props;

  const textValue = typeof value === "string" ? value : "";
  const check = useFieldCheck(value, rest);
  const shownError = hasFieldError(error) ? error : check.message;
  const hasError = hasFieldError(shownError);
  const isError = Boolean(hasError || status === "error");
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  const rightOpts = {
    status,
    hasError,
    clearable,
    onClear: () => {
      onChange?.("");
      onClear?.();
    },
    copyable,
    copyValue: copyValue ?? textValue,
    rightAction
  } as const;

  return (
    <Box w={resolveFieldWidth(fullWidth, w)}>
      <JsonInput
        {...rest}
        {...check.handlers}
        w="100%"
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        value={value}
        onChange={onChange}
        error={renderFieldError(shownError, status, statusMessage)}
        validationError={validationError ? renderFieldError(validationError) : undefined}
        styles={resolveFieldStyles(monospace, styles, isError)}
        rightSection={resolveRightSection(rightSection, textValue.length > 0, rightOpts)}
        rightSectionWidth={resolveRightSectionWidth(rightSectionWidth, rightSection, textValue.length > 0, rightOpts)}
      />
      <FieldMetaFooter
        hint={hint}
        status={status}
        statusMessage={hasRenderedError ? undefined : statusMessage}
        showCount={showCount}
        valueLength={textValue.length}
      />
    </Box>
  );
}

export type AppCheckboxProps = CheckboxProps &
  Pick<FieldUxOptions, "hint" | "compact" | "tooltip" | "showOptional" | "status" | "statusMessage">;

export function AppCheckbox({
  hint,
  compact,
  tooltip,
  showOptional,
  status,
  statusMessage,
  label,
  error,
  styles,
  ...rest
}: Readonly<AppCheckboxProps>) {
  const hasError = hasFieldError(error);
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  return (
    <Box>
      <Checkbox
        {...rest}
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        error={renderFieldError(error, status, statusMessage)}
        styles={resolveToggleStyles(styles, "checkbox")}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppCheckboxGroupProps = CheckboxGroupProps &
  Pick<FieldUxOptions, "hint" | "compact" | "tooltip" | "showOptional" | "status" | "statusMessage">;

export function AppCheckboxGroup({
  hint,
  compact,
  tooltip,
  showOptional,
  status,
  statusMessage,
  label,
  error,
  labelProps,
  errorProps,
  children,
  ...rest
}: Readonly<AppCheckboxGroupProps>) {
  const hasError = hasFieldError(error);
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  return (
    <Box>
      <Checkbox.Group
        {...rest}
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        labelProps={resolveFieldLabelProps(labelProps)}
        errorProps={resolveFieldErrorProps(errorProps)}
        error={renderFieldError(error, status, statusMessage)}
      >
        {children}
      </Checkbox.Group>
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppSwitchProps = SwitchProps &
  Pick<FieldUxOptions, "hint" | "compact" | "tooltip" | "showOptional" | "status" | "statusMessage">;

export function AppSwitch({
  hint,
  compact,
  tooltip,
  showOptional,
  status,
  statusMessage,
  label,
  error,
  styles,
  ...rest
}: Readonly<AppSwitchProps>) {
  const hasError = hasFieldError(error);
  const hasRenderedError = Boolean(hasError || (status === "error" && statusMessage));
  return (
    <Box>
      <Switch
        {...rest}
        size={rest.size ?? resolveFieldSize(compact)}
        label={renderFieldLabel(label, { required: rest.required, showOptional, tooltip })}
        error={renderFieldError(error, status, statusMessage)}
        styles={resolveToggleStyles(styles, "switch")}
      />
      <FieldMetaFooter hint={hint} status={status} statusMessage={hasRenderedError ? undefined : statusMessage} />
    </Box>
  );
}

export type AppSegmentedControlProps = SegmentedControlProps & Pick<FieldUxOptions, "compact">;

export function AppSegmentedControl({ compact, styles, ...rest }: Readonly<AppSegmentedControlProps>) {
  return (
    <SegmentedControl
      {...rest}
      size={rest.size ?? resolveFieldSize(compact)}
      styles={resolveSegmentedStyles(styles)}
    />
  );
}
