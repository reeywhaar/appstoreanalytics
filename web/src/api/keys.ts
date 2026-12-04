import type { Ask } from "@app/api/actions";

/** Every query key, in one object, so what one change makes stale is found by prefix. */
export const qk = {
  me: ["me"] as const,
  apps: ["apps"] as const,
  status: ["status"] as const,
  relay: ["relay"] as const,
  sessions: ["sessions"] as const,
  hooks: ["hooks"] as const,
  /** Under hooks, so a change to the settings makes the list stale too. */
  deliveries: ["hooks", "deliveries"] as const,
  hook: (id: number) => ["hooks", "delivery", id] as const,
  /** Where each app sends, under hooks, so a change to the addresses makes it stale too. */
  apple: ["hooks", "apple"] as const,
  /** A range of days, for a finished sync to make stale by prefix. */
  reports: ["report"] as const,
  report: (ask: Ask) =>
    ["report", ask.days, ask.app ?? "", ask.from ?? "", ask.to ?? ""] as const,
  /** One measure by country over a range; under report, so a sync makes it stale too. */
  countries: (from: string, to: string, app: string, measure: string) =>
    ["report", "countries", from, to, app, measure] as const,
  /** Every day of one app or all, for the charts; under report, so a sync makes it stale too. */
  history: (app: string) => ["report", "history", app] as const,
};
