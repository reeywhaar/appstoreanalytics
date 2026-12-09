import { useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { getStatus, postSync } from "@app/api/actions";
import { qk } from "@app/api/keys";
import { messageOf } from "@app/api/transport";
import type { AppRequests, Part, Status as Synced } from "@app/api/types";
import { copy } from "@app/clipboard";
import { Button } from "@app/components/Button";
import { Dialog } from "@app/components/Dialog";
import { Dummy } from "@app/components/Dummy";
import { ago, moment } from "@app/format";
import { pending } from "@app/islands/app/pending";

/**
 * What has been read from Apple, when, and what went wrong: the page somebody opens when a
 * number looks missing.
 */
export function Status() {
  const client = useQueryClient();
  const status = useQuery({ queryKey: qk.status, queryFn: getStatus });
  const sync = useMutation({
    mutationFn: postSync,
    onSuccess: () => client.invalidateQueries({ queryKey: qk.status }),
  });
  const s = status.data;

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-col gap-4 px-2 pt-2 pb-6 sm:gap-6 sm:px-4 sm:pt-4 sm:pb-12">
      {/* Beside the title where there is room, and under it where there is not. */}
      <div className="flex flex-col gap-1">
        <div className="flex items-center gap-3">
          <h1 className="text-lg font-semibold">Status</h1>
          <span className="hidden flex-1 sm:block">
            {s ? <LastSync status={s} /> : null}
          </span>
          <span className="flex-1 sm:hidden" />
          <Button
            variant="solid"
            size="bar"
            disabled={!s || s.running || sync.isPending}
            onClick={() => sync.mutate()}
          >
            {s?.running ? "Syncing…" : "Sync now"}
          </Button>
        </div>
        <span className="sm:hidden">{s ? <LastSync status={s} /> : null}</span>
      </div>
      {sync.error ? (
        <p className="text-sm text-accent">{messageOf(sync.error)}</p>
      ) : null}
      <p className="text-sm text-muted">
        A sync runs every hour on its own. It reads the analytics reports Apple
        has made since the last one, and on the first asks Apple to make them,
        with history back to 2024.
      </p>
      {status.error ? (
        <p className="text-sm text-accent">{messageOf(status.error)}</p>
      ) : !s ? (
        <Dummy className="h-64" />
      ) : (
        <dl className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg">
          <Row title="Apps" part={s.apps.part} now={s.reading === "apps"}>
            {s.apps.count === 1 ? "1 app" : `${s.apps.count} apps`}
          </Row>
          <Row
            title="Analytics reports"
            part={s.analytics.part}
            now={s.reading === "analytics"}
          >
            {s.analytics.instances
              ? `${s.analytics.instances} ${s.analytics.instances === 1 ? "report" : "reports"} read, measuring ${s.analytics.first} to ${s.analytics.last}`
              : pending(s)}
          </Row>
          {s.sales.on ? (
            <>
              <Row
                title="Sales reports"
                part={s.sales.part}
                now={s.reading === "sales"}
              >
                {s.sales.days
                  ? `${s.sales.days} days read, ${s.sales.first} to ${s.sales.last}. They fill in downloads, purchases and proceeds for the days analytics reports have not reached yet.`
                  : "None read yet. They fill in downloads, purchases and proceeds for the days analytics reports have not reached yet."}
              </Row>
              <Row
                title="Exchange rates"
                part={s.rates.part}
                now={s.reading === "rates"}
              >
                {s.rates.at
                  ? `Read ${ago(s.rates.at)}, for sales reports' proceeds in other currencies`
                  : "None read yet"}
              </Row>
            </>
          ) : null}
        </dl>
      )}
      {s && s.requests.length > 0 ? <Requests requests={s.requests} /> : null}
    </main>
  );
}

/** What each part of a sync is called. */
const partNames: Record<NonNullable<Synced["reading"]>, string> = {
  apps: "apps",
  analytics: "analytics reports",
  sales: "sales reports",
  rates: "exchange rates",
};

/**
 * The last sync in a line: when it ran, and whether everything went through, or that one is
 * running now and which part of it.
 */
function LastSync({ status: s }: { status: Synced }) {
  if (s.running) {
    return (
      <span className="inline-flex items-center gap-1.5 text-sm text-muted">
        <span className="size-2 animate-pulse rounded-full bg-series" />
        Syncing now{s.reading ? `: ${partNames[s.reading]}` : ""}
      </span>
    );
  }
  const parts: [string, Part][] = [
    ["apps", s.apps.part],
    ["analytics", s.analytics.part],
    ...(s.sales.on
      ? ([
          ["sales", s.sales.part],
          ["rates", s.rates.part],
        ] as [string, Part][])
      : []),
  ];
  const last = Math.max(0, ...parts.map(([, p]) => p.ran_at ?? 0));
  if (last === 0) {
    return <span className="text-sm text-muted">Not synced yet</span>;
  }
  const failed = parts
    .filter(([, p]) => p.error)
    .map(([name]) => partNames[name as NonNullable<Synced["reading"]>]);
  return (
    <span className="text-sm text-muted">
      Last sync {moment(last)}, {ago(last)} ·{" "}
      {failed.length === 0 ? (
        <span className="text-up">✓ everything went through</span>
      ) : (
        <span className="text-down">
          ! {failed.join(", ")} did not go through
        </span>
      )}
    </span>
  );
}

/**
 * Each app's analytics reports: how many have been read, then its snapshot and its daily reports
 * in a line, and why the last sync could not read it, when it could not. A card an app rather than
 * a table, since each says a sentence rather than fills columns, and most of a table of them said
 * "Asked" on every row.
 */
function Requests({ requests }: { requests: AppRequests[] }) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="font-medium">Analytics reports by app</h2>
      <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-bg">
        {requests.map((r) => (
          <li key={r.app_id} className="flex flex-col gap-0.5 px-4 py-2.5">
            <span className="flex flex-wrap items-baseline gap-x-2">
              <span className="font-medium">{r.name}</span>
              <span className="text-xs text-faint tabular-nums">
                {r.read} {r.read === 1 ? "report" : "reports"}
              </span>
            </span>
            {quietFor(r) !== null ? (
              <span className="text-xs text-faint">
                No reports from Apple in {quietFor(r)} days: most likely not
                released yet.
              </span>
            ) : (
              <span className="text-xs text-muted">
                <Snapshot of={r} /> · <Daily of={r} />
              </span>
            )}
            {r.problem ? (
              <span className="text-xs text-down">
                <span aria-hidden="true">! </span>
                {r.problem}
                {r.problem_details ? (
                  <Details
                    title={r.name}
                    why={r.problem}
                    details={r.problem_details}
                  />
                ) : null}
              </span>
            ) : null}
          </li>
        ))}
      </ul>
      <p className="text-xs text-faint">
        An ongoing request makes a report every day from when it is asked for; a
        snapshot makes one, once, of the history back to January 2024. Apple
        delivers the first within one to two days and says nothing of a request
        in between. It stops an ongoing request nobody downloads, and the next
        sync asks again.
      </p>
    </section>
  );
}

/** A week: Apple delivers a snapshot within a day or two, so one with nothing after it has none. */
const snapshotDue = 7 * 86400;

/** Three days: Apple delivers the first daily report within a day or two of being asked. */
const dailyDue = 3 * 86400;

/**
 * How many days an app has had nothing at all from Apple, once that is past a week, or null. Apple
 * makes reports only of what happened, so an app with neither its history nor a day's report a
 * week after asking is most likely one that is not out: its requests stand, and stay empty.
 */
function quietFor(r: AppRequests): number | null {
  const since = Math.min(
    r.snapshot_since ?? Infinity,
    r.ongoing_since ?? Infinity,
  );
  const quiet = Date.now() / 1000 - since;
  if (
    r.read > 0 ||
    r.snapshot_latest !== null ||
    r.ongoing_latest !== null ||
    !(quiet > snapshotDue)
  ) {
    return null;
  }
  return Math.floor(quiet / 86400);
}

/** Where an app's history stands: received, on its way, never delivered, or not asked for. */
function Snapshot({ of: r }: { of: AppRequests }) {
  if (r.snapshot_since === null) {
    return <span className="text-faint">no snapshot</span>;
  }
  // When it was received here, which has a time; the day Apple dates it by, for one received
  // before that was kept.
  if (r.snapshot_latest !== null) {
    return (
      <>
        snapshot received{" "}
        {r.snapshot_received_at !== null
          ? moment(r.snapshot_received_at)
          : r.snapshot_latest}
      </>
    );
  }
  if (Date.now() / 1000 - r.snapshot_since > snapshotDue) {
    return (
      <span className="text-warn">
        snapshot asked {moment(r.snapshot_since)}, delivered nothing
      </span>
    );
  }
  return <>snapshot asked {moment(r.snapshot_since)}, on its way</>;
}

/** Where an app's daily reports stand: the latest, the first on its way, stopped, or not asked. */
function Daily({ of: r }: { of: AppRequests }) {
  if (r.ongoing === null) {
    return <span className="text-faint">daily reports not asked</span>;
  }
  if (r.ongoing === "stopped") {
    return (
      <span className="text-warn">
        daily reports stopped by Apple; the next sync asks again
      </span>
    );
  }
  if (r.ongoing_latest !== null) {
    return (
      <>
        latest report{" "}
        {r.ongoing_received_at !== null
          ? moment(r.ongoing_received_at)
          : r.ongoing_latest}
      </>
    );
  }
  if (
    r.ongoing_since !== null &&
    Date.now() / 1000 - r.ongoing_since > dailyDue
  ) {
    return <>no daily reports yet</>;
  }
  return (
    <>
      daily reports asked{" "}
      {r.ongoing_since === null ? "" : moment(r.ongoing_since)}, the first on
      its way
    </>
  );
}

/**
 * One part of the sync: what it has read, and how it last went — or, while it is being read,
 * that it is, since how it went last time is no longer the news.
 */
function Row({
  title,
  part,
  now,
  children,
}: {
  title: string;
  part: Part;
  now: boolean;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1 px-4 py-3">
      <dt className="flex flex-wrap items-baseline gap-x-2">
        <span className="font-medium">{title}</span>
        {/* Text, not a flex box: a flex box takes its baseline from its first item, and the dot,
            having no text, would set it at its own bottom edge and pull the line askew. The dot
            sits on the middle of the letters instead. */}
        <span className="text-xs text-faint">
          {now ? (
            <>
              <span className="mr-1.5 inline-block size-1.5 animate-pulse rounded-full bg-series align-middle" />
              reading now
            </>
          ) : part.ok_at ? (
            `went through ${ago(part.ok_at)}`
          ) : part.ran_at ? (
            `tried ${ago(part.ran_at)}`
          ) : (
            "not run yet"
          )}
        </span>
      </dt>
      <dd className="text-sm text-muted">{children}</dd>
      {part.error && !now ? (
        <dd className="text-sm text-down">
          <span aria-hidden="true">! </span>
          {part.error}
          {part.details ? (
            <Details title={title} why={part.error} details={part.details} />
          ) : null}
        </dd>
      ) : null}
    </div>
  );
}

/**
 * The rest of what is known of a failure, behind a link at the end of its sentence: the request
 * and Apple's whole response, which the sentence's advice ("check the key id…") is a guess from
 * and does not always match.
 */
function Details({
  title,
  why,
  details,
}: {
  title: string;
  why: string;
  details: string;
}) {
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  return (
    <>
      {" "}
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="text-muted underline decoration-dotted underline-offset-2 hover:text-fg"
      >
        Details
      </button>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={title}
        wide
        actions={
          <Button
            size="bar"
            onClick={async () => {
              if (!(await copy(details))) return;
              setCopied(true);
              window.setTimeout(() => setCopied(false), 1200);
            }}
          >
            {copied ? "Copied" : "Copy"}
          </Button>
        }
      >
        <div className="flex flex-col gap-3 pb-4 text-sm">
          <p className="text-down">{why}</p>
          <pre className="overflow-x-auto rounded-md bg-fill p-3 font-mono text-xs whitespace-pre-wrap break-all text-fg">
            {details}
          </pre>
        </div>
      </Dialog>
    </>
  );
}
