"use client";

import { kindFor } from "../../ref-options";
import { RefInput, type RefInputProps } from "../ref-input";
import { AppTextInput as PlainTextInput, type AppTextInputProps } from "./fields";

/** A text field whose label names something the platform can list offers that list; typing stays free. */
export function AppTextInput(props: Readonly<AppTextInputProps>) {
  const name = props.label ?? props["aria-label"];
  return typeof name === "string" && kindFor(name)
    ? <RefInput {...(props as unknown as RefInputProps)} />
    : <PlainTextInput {...props} />;
}
