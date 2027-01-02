/**
 * Blueprint: list limits, reserved sizes and shared wording of the overview cards.
 */

/** Rows a card shows; the feature's own screen holds them all. */
export const ROW_LIMIT = 5;
/** Timeline lines shown on the incident card. */
export const TIMELINE_ROWS = 4;
/** Services the uptime card shows before "show all". */
export const UPTIME_PREVIEW = 4;
/** A card's data is stale after this many missed check intervals. */
export const STALE_INTERVALS = 2;

/** One list row and the space between rows, in px; skeleton and empty state reserve the same height. */
export const ROW_HEIGHT = 20;
export const ROW_GAP = 6;
export const LIST_HEIGHT = ROW_LIMIT * ROW_HEIGHT + (ROW_LIMIT - 1) * ROW_GAP;

/** Reserved card heights in px, the same while loading, loaded, empty and failed. */
export const CARD_HEIGHT = { list: 380, tall: 460 } as const;
export type CardSize = keyof typeof CARD_HEIGHT;

export const CARD_TEXT = {
  retry: "Retry",
  loading: (title: string) => `Loading ${title}`,
  notConfigured: "Not configured",
  noneYet: (unit: string) => `No ${unit} yet.`,
  saving: "Saving…",
  removing: "Removing…",
  stale: "Stale"
} as const;
