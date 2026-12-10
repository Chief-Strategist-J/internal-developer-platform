export interface SettingSpec {
  readonly key: string;
  readonly label: string;
  readonly help: string;
  readonly group: string;
  readonly kind: "number" | "text" | "list";
  readonly fallback: string;
  readonly limit?: string;
}

export interface LiveSettings {
  readonly settings: Readonly<Record<string, { readonly value: number | string | readonly string[]; readonly source: "platform" | "tenant" }>>;
  readonly version: number;
}
