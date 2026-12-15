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

export const theme = createTheme({
  primaryColor: "olive",
  primaryShade: { light: 7, dark: 5 },
  colors: { olive, sand },
  fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif",
  fontFamilyMonospace: "'JetBrains Mono', ui-monospace, monospace",
  fontSizes: { xs: "0.75rem", sm: "0.8125rem", md: "0.875rem", lg: "1rem", xl: "1.125rem" },
  headings: {
    fontFamily: "Inter, system-ui, sans-serif",
    fontWeight: "600",
    sizes: { h1: { fontSize: "1.375rem" }, h2: { fontSize: "1.125rem" }, h3: { fontSize: "1rem" }, h4: { fontSize: "0.875rem" } }
  },
  spacing: { xs: "0.375rem", sm: "0.5rem", md: "0.75rem", lg: "1rem", xl: "1.5rem" },
  defaultRadius: "md",
  cursorType: "pointer",
  autoContrast: true,
  components: {
    Paper: { defaultProps: { withBorder: true, p: "md", radius: "md" } },
    Alert: {
      defaultProps: { radius: "md", p: "sm" },
      styles: { message: { color: "var(--text-primary)" }, title: { color: "var(--text-primary)" } }
    },
    Fieldset: {
      defaultProps: { radius: "md", p: "sm" },
      styles: { legend: { fontWeight: 600, fontSize: "var(--mantine-font-size-xs)" } }
    },
    Button: { defaultProps: { size: "xs" } },
    TextInput: { defaultProps: { size: "xs" } },
    PasswordInput: { defaultProps: { size: "xs" } },
    Select: { defaultProps: { size: "xs" } },
    NativeSelect: { defaultProps: { size: "xs" } },
    Autocomplete: { defaultProps: { size: "xs" } },
    TagsInput: { defaultProps: { size: "xs" } },
    NumberInput: { defaultProps: { size: "xs" } },
    Textarea: { defaultProps: { size: "xs" } },
    JsonInput: { defaultProps: { size: "xs" } },
    Checkbox: { defaultProps: { size: "xs" } },
    Switch: { defaultProps: { size: "xs" } },
    Table: {
      defaultProps: { verticalSpacing: "xs", striped: true, highlightOnHover: true, withTableBorder: true },
      styles: {
        th: {
          fontSize: "0.6875rem",
          textTransform: "uppercase",
          letterSpacing: "0.04em",
          color: "var(--text-secondary)",
          fontWeight: 600,
          whiteSpace: "nowrap"
        }
      }
    },
    Modal: {
      styles: {
        header: { borderBottom: "1px solid var(--border-subtle)" },
        title: { fontWeight: 600 }
      }
    },
    Drawer: {
      styles: {
        header: { borderBottom: "1px solid var(--border-subtle)" },
        title: { fontWeight: 600 }
      }
    },
    Badge: { styles: { root: { textTransform: "none" } } }
  }
});
