import { createTheme, MantineColorsTuple } from "@mantine/core";

const olive: MantineColorsTuple = ["#f4f9ea", "#e8f1d8", "#cfe3b0", "#b5d385", "#9fc562", "#8bb34a", "#6f9435", "#567526", "#43591f", "#2f3f14"];
const sand: MantineColorsTuple = ["#fbf7ef", "#f5eee4", "#ebe0cd", "#ddd0bd", "#cbbba3", "#b09d82", "#8a7a60", "#6b5e49", "#4d4334", "#302a20"];

export const THEME_STATUS_COLOR = {
  active: "olive",
  info: "olive",
  ok: "green",
  warn: "orange",
  pending: "yellow",
  danger: "red",
  neutral: "gray"
} as const;

export const UI_SPACE = {
  sm: 8,
  lg: 16
} as const;

export const theme = createTheme({
  primaryColor: "olive",
  primaryShade: { light: 7, dark: 5 },
  colors: { olive, sand },
  fontFamily: "var(--font-sans), Roboto, system-ui, -apple-system, 'Segoe UI', sans-serif",
  fontFamilyMonospace: "var(--font-mono), 'Roboto Mono', ui-monospace, SFMono-Regular, Menlo, monospace",
  fontSizes: { xs: "11px", sm: "12px", md: "13px", lg: "15px", xl: "17px" },
  headings: {
    fontFamily: "var(--font-display), 'Plus Jakarta Sans', var(--font-sans), Roboto, sans-serif",
    fontWeight: "500",
    sizes: {
      h1: { fontSize: "20px", lineHeight: "1.25", fontWeight: "500" },
      h2: { fontSize: "17px", lineHeight: "1.3", fontWeight: "500" },
      h3: { fontSize: "14px", lineHeight: "1.35", fontWeight: "500" },
      h4: { fontSize: "13px", lineHeight: "1.4", fontWeight: "500" }
    }
  },
  spacing: { xs: "4px", sm: "8px", md: "8px", lg: "16px", xl: "16px" },
  radius: { xs: "8px", sm: "8px", md: "8px", lg: "16px", xl: "16px" },
  defaultRadius: "sm",
  cursorType: "pointer",
  autoContrast: true,
  components: {
    Stack: { defaultProps: { gap: UI_SPACE.lg } },
    Group: { defaultProps: { gap: UI_SPACE.sm } },
    SimpleGrid: { defaultProps: { spacing: UI_SPACE.lg, verticalSpacing: UI_SPACE.lg } },
    Grid: { defaultProps: { gutter: UI_SPACE.lg } },
    Paper: { defaultProps: { withBorder: true, p: UI_SPACE.lg, radius: "lg", shadow: "none" } },
    Card: { defaultProps: { withBorder: true, p: UI_SPACE.lg, radius: "lg", shadow: "none" } },
    Alert: {
      defaultProps: { radius: "lg", p: UI_SPACE.lg },
      styles: { message: { color: "var(--text-primary)" }, title: { color: "var(--text-primary)" } }
    },
    Fieldset: {
      defaultProps: { radius: "lg", p: UI_SPACE.lg },
      styles: {
        legend: {
          fontWeight: 500,
          fontSize: "var(--mantine-font-size-xs)",
          paddingInline: UI_SPACE.sm,
          background: "var(--bg-surface-elevated)",
          border: "1px solid var(--border-subtle)",
          textTransform: "uppercase",
          letterSpacing: "0.04em",
          borderRadius: "var(--mantine-radius-sm)"
        }
      }
    },
    Popover: { defaultProps: { radius: "lg", shadow: "none" } },
    Tabs: {
      styles: {
        list: { gap: UI_SPACE.sm, borderBottom: "1px solid var(--border-subtle)" },
        tab: {
          paddingInline: UI_SPACE.lg,
          paddingBlock: UI_SPACE.sm,
          fontWeight: 500,
          fontSize: "var(--mantine-font-size-sm)",
          borderRadius: "var(--mantine-radius-sm) var(--mantine-radius-sm) 0 0",
          transition: "color 150ms var(--ease-ui), background-color 150ms var(--ease-ui), border-color 150ms var(--ease-ui)"
        }
      }
    },
    Button: { defaultProps: { size: "sm", radius: "xl" } },
    ActionIcon: { defaultProps: { size: "md", radius: "xl" } },
    TextInput: { defaultProps: { size: "sm", radius: "sm" } },
    PasswordInput: { defaultProps: { size: "sm", radius: "sm" } },
    Select: { defaultProps: { size: "sm", radius: "sm" } },
    NativeSelect: { defaultProps: { size: "sm", radius: "sm" } },
    Autocomplete: { defaultProps: { size: "sm", radius: "sm" } },
    TagsInput: { defaultProps: { size: "sm", radius: "sm" } },
    MultiSelect: { defaultProps: { size: "sm", radius: "sm" } },
    PillsInput: { defaultProps: { size: "sm", radius: "sm" } },
    FileInput: { defaultProps: { size: "sm", radius: "sm" } },
    NumberInput: { defaultProps: { size: "sm", radius: "sm" } },
    Textarea: { defaultProps: { size: "sm", radius: "sm" } },
    JsonInput: { defaultProps: { size: "sm", radius: "sm" } },
    Checkbox: { defaultProps: { size: "sm", radius: "sm" } },
    Switch: { defaultProps: { size: "sm" } },
    SegmentedControl: { defaultProps: { size: "sm", radius: "xl" } },
    Pill: { defaultProps: { radius: "md" } },
    Table: {
      defaultProps: {
        verticalSpacing: UI_SPACE.sm,
        horizontalSpacing: UI_SPACE.lg,
        striped: true,
        highlightOnHover: true,
        withTableBorder: true,
        stickyHeader: true,
        fz: "sm"
      },
      styles: {
        table: {
          borderColor: "var(--border-subtle)"
        },
        thead: {
          backgroundColor: "var(--bg-surface-elevated)"
        },
        th: {
          fontSize: "0.75rem",
          textTransform: "uppercase",
          letterSpacing: "0.04em",
          color: "var(--text-primary)",
          fontWeight: 600,
          whiteSpace: "nowrap",
          backgroundColor: "var(--bg-surface-elevated)",
          borderBottom: "1px solid var(--border-subtle)"
        },
        td: {
          fontVariantNumeric: "tabular-nums"
        }
      }
    },
    Modal: {
      defaultProps: { radius: "lg", shadow: "none", centered: true },
      styles: {
        header: {
          borderBottom: "1px solid var(--border-subtle)",
          backgroundColor: "var(--bg-surface-elevated)",
          padding: UI_SPACE.lg
        },
        body: { padding: UI_SPACE.lg },
        title: { fontWeight: 600, color: "var(--text-primary)" }
      }
    },
    Drawer: {
      defaultProps: { radius: "lg", shadow: "none" },
      styles: {
        header: {
          borderBottom: "1px solid var(--border-subtle)",
          backgroundColor: "var(--bg-surface-elevated)",
          padding: UI_SPACE.lg
        },
        body: { padding: UI_SPACE.lg },
        title: { fontWeight: 600, color: "var(--text-primary)" }
      }
    },
    Badge: {
      defaultProps: { radius: "md" },
      styles: { root: { textTransform: "none" } }
    }
  }
});
