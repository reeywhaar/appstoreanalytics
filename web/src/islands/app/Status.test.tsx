import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { AppRequests, Part, Status as Synced } from "@app/api/types";
import { moment } from "@app/format";
import { Status } from "@app/islands/app/Status";
import { mount } from "@app/test/harness";

const now = Date.now() / 1000;
const received = Math.floor(now) - 7200;
const part: Part = { ran_at: now - 60, ok_at: now - 60, error: null };
const app = (name: string, r: Partial<AppRequests>): AppRequests => ({
  app_id: name,
  name,
  read: 0,
  ongoing: "running",
  ongoing_since: now - 13 * 86400,
  ongoing_latest: null,
  ongoing_received_at: null,
  snapshot_since: now - 13 * 86400,
  snapshot_latest: null,
  snapshot_received_at: null,
  problem: null,
  ...r,
});

let requests: AppRequests[] = [];
vi.mock("@app/api/actions", () => ({
  getStatus: (): Promise<Synced> =>
    Promise.resolve({
      running: false,
      requests,
      reading: null,
      apps: { count: requests.length, part },
      analytics: {
        first: null,
        last: null,
        instances: 0,
        requested_apps: requests.length,
        requested_since: now - 13 * 86400,
        part,
      },
      sales: { on: false, first: null, last: null, days: 0, part },
      rates: { at: null, part },
    }),
  postSync: () => Promise.resolve({ started: true }),
}));

describe("an app's analytics reports", () => {
  it("say an app with nothing from Apple for over a week is most likely not out", async () => {
    requests = [
      app("PlayMyPlan", {}),
      app("Wallape", {
        read: 42,
        snapshot_latest: "2026-11-17",
        ongoing_latest: "2026-11-28",
      }),
      app("Balo", { ongoing_since: now - 3600, snapshot_since: now - 3600 }),
      app("Roobe", {
        read: 7,
        snapshot_latest: "2026-11-15",
        snapshot_received_at: received,
        ongoing_latest: "2026-11-29",
        ongoing_received_at: received,
      }),
    ];
    mount(<Status />);
    expect(
      await screen.findByText(
        "No reports from Apple in 13 days: most likely not released yet.",
      ),
    ).toBeDefined();
    expect(
      screen.getByText(/snapshot received 2026-11-17/).textContent,
    ).toContain("latest report 2026-11-28");
    // Asked an hour ago: on its way, not quiet.
    expect(screen.getByText(/the first on its way/)).toBeDefined();
    // Received here, with the time it was, rather than the day Apple dates it by.
    expect(
      screen.getByText(new RegExp(`snapshot received ${moment(received)}`))
        .textContent,
    ).toContain(`latest report ${moment(received)}`);
  });
});
