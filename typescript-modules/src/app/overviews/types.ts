import type React from "react";

export interface OverviewProps {
  token: string;
  baseUrl: string;
  /** Opens another screen from the side menu by its feature id. */
  open: (featureId: string) => void;
}

/** Overview page per feature id. A feature without an entry has no Overview tab. */
export type Overviews = Record<string, React.ComponentType<OverviewProps>>;
