"use client";

import { kindFor } from "../../ref-options";
import { RefInput, type RefInputProps } from "../ref-input";
import { AppTextInput as PlainTextInput, type AppTextInputProps } from "./fields";

/** A text field whose label names something the platform can list offers that list; typing stays free. */
export function AppTextInput(props: Readonly<AppTextInputProps>) {
  return typeof props.label === "string" && kindFor(props.label)
    ? <RefInput {...(props as unknown as RefInputProps)} />
    : <PlainTextInput {...props} />;
}
