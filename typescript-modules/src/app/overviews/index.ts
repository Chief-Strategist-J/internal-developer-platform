import { BUSINESS_OVERVIEWS } from "./business";
import { DELIVERY_OVERVIEWS } from "./delivery";
import { PLATFORM_OVERVIEWS } from "./platform";
import type { Overviews } from "./types";

export const OVERVIEWS: Overviews = { ...DELIVERY_OVERVIEWS, ...PLATFORM_OVERVIEWS, ...BUSINESS_OVERVIEWS };
