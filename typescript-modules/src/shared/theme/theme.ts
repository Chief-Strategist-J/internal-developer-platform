import { createTheme, defaultVariantColorsResolver, MantineColorsTuple, type VariantColorsResolver } from "@mantine/core";

// shortcut: the accent keeps its old name `olive` but is neutral (white buttons in dark); rename with a TASK-15 pass.
const olive: MantineColorsTuple = ["#f4f4f5", "#e8e8ea", "#d4d4d6", "#b9b9bb", "#a1a1a4", "#808083", "#5c5c5f", "#404043", "#333336", "#29292b"];
/** Mantine's dark scale, sampled from docs/assets/stacks-watch: text, dimmed, border, card, page. */
const dark: MantineColorsTuple = ["#f4f4f5", "#d4d4d6", "#b9b9bb", "#96969a", "#3b3b3b", "#333333", "#292929", "#141416", "#101012", "#0a0a0c"];
const sand: MantineColorsTuple = ["#ffffff", "#fafafa", "#f4f4f5", "#e4e4e7", "#d4d4d8", "#a1a1aa", "#71717a", "#52525b", "#27272a", "#09090b"];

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

/** Rows a rich table shows before "View all". */
export const TABLE_PREVIEW_ROWS = 5;

/** Text on the filled accent follows the scheme: autoContrast cannot see that the dark accent is white. */
const variantColorResolver: VariantColorsResolver = (input) => {
  const resolved = defaultVariantColorsResolver(input);
  return input.variant === "filled" && (input.color ?? "olive") === "olive" ? { ...resolved, color: "var(--on-primary)" } : resolved;
};

export const theme = createTheme({
  variantColorResolver,
  primaryColor: "olive",
  primaryShade: { light: 7, dark: 1 },
  colors: { olive, sand, dark },
  fontFamily: "var(--font-sans), Inter, system-ui, -apple-system, 'Segoe UI', sans-serif",
  fontFamilyMonospace: "var(--font-mono), 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace",
  fontSizes: { xs: "11px", sm: "12px", md: "13px", lg: "15px", xl: "17px" },
  headings: {
    fontFamily: "var(--font-display), 'Plus Jakarta Sans', var(--font-sans), Inter, sans-serif",
    fontWeight: "600",
    sizes: {
      h1: { fontSize: "22px", lineHeight: "1.25", fontWeight: "600" },
      h2: { fontSize: "18px", lineHeight: "1.3", fontWeight: "600" },
      h3: { fontSize: "14px", lineHeight: "1.35", fontWeight: "600" },
      h4: { fontSize: "13px", lineHeight: "1.4", fontWeight: "600" }
    }
  },
  spacing: { xs: "4px", sm: "8px", md: "8px", lg: "16px", xl: "24px" },
  radius: { xs: "4px", sm: "6px", md: "8px", lg: "10px", xl: "12px" },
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
          letterSpacing: "0.05em",
          borderRadius: "var(--mantine-radius-sm)"
        }
      }
    },
    Popover: { defaultProps: { radius: "lg", shadow: "none" } },
    Tabs: {
      styles: {
        list: { gap: 4, borderBottom: "1px solid var(--border-subtle)" },
        tab: {
          paddingInline: 12,
          paddingBlock: UI_SPACE.sm,
          fontWeight: 500,
          fontSize: "var(--mantine-font-size-sm)",
          borderRadius: "var(--mantine-radius-sm) var(--mantine-radius-sm) 0 0",
          transition: "color 140ms var(--ease-ui), background-color 140ms var(--ease-ui), border-color 140ms var(--ease-ui)"
        }
      }
    },
    Button: { defaultProps: { size: "sm", radius: "sm" } },
    ActionIcon: { defaultProps: { size: "md", radius: "sm" } },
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
    Checkbox: { defaultProps: { size: "sm", radius: "xs" } },
    Switch: { defaultProps: { size: "sm" } },
    SegmentedControl: { defaultProps: { size: "sm", radius: "sm" } },
    Pill: { defaultProps: { radius: "sm" } },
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
          fontSize: "11px",
          textTransform: "uppercase",
          letterSpacing: "0.05em",
          color: "var(--text-secondary)",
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
        title: { fontWeight: 600, color: "var(--text-primary)", letterSpacing: "-0.015em" }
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
        title: { fontWeight: 600, color: "var(--text-primary)", letterSpacing: "-0.015em" }
      }
    },
    Badge: {
      defaultProps: { radius: "sm" },
      styles: { root: { textTransform: "none" } }
    }
  }
});
