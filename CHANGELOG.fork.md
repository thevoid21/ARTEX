# Fork changelog

Changes made in this fork (`thevoid21/ARTEX`) on top of the upstream project
([`BaaRai/ARTEX`](https://github.com/BaaRai/ARTEX)). The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

- **Upstream's own history stays in [`CHANGELOG.md`](CHANGELOG.md), which this fork does not edit.** Keeping the
  two apart means merging upstream never conflicts in the changelog, and upstream's release workflow keeps
  reading its own file.
- Entries here describe fork changes only. They live on the `dev` branch; `main` mirrors upstream.
- The release-notes script accepts a path, so a fork section can be extracted the same way:
  `scripts/extract-changelog-section.sh <version> CHANGELOG.fork.md`.
- **Base:** upstream `main` at `8f91643` (v0.7.1 plus 67 later commits), merged on 2026-12-02. Earlier base: `b86a475`.

## [Unreleased]

### Merged

- **Upstream `main` merged into `dev`** (2026-12-02): the v0.7.1 release (tag `v0.7.1`) and the 67 upstream commits after
  the previous merge point (CA key lockdown, egress policy for custom HTTP tools, sandbox worker cleanup, the Apple
  Silicon image fix, report pagination, a Portuguese locale and more; see `CHANGELOG.md`). No conflicts. The new `pt-BR`
  locale needed translations for this fork's strings, added in the same change.

### Added

- **Agents can edit a finding: new `edit_finding` tool** (2026-12-07). Agents could register a finding, write its report,
  bind traffic, merge and delete, but not correct one: a wrong severity, a vague name, or an out-of-date summary or PoC
  could only be fixed by a person in the UI. (First shipped as `update_finding`, renamed because it differed from
  `update_finding_report` by one word and the two were mixed up.)
  - `edit_finding(reason, finding_id | finding_node_id, name?, vulnclass?, severity?, summary?, evidence?, counterevidence?,
    confidence_rationale?, asset_ids?, report?, evidence_version?, poe_level?, evidence_quotes?)` changes only the fields
    that are passed, and covers every part of a finding except its status. `evidence` is the evidence / PoC text (`poc`
    is accepted as another name); replacing it overwrites the text and marks the detailed report as out of date.
    `counterevidence` and `confidence_rationale` are the two optional notes (an empty string clears one). `asset_ids`
    replaces the affected assets (every id must be a real asset; an empty list means none) and keeps the node's anchors in
    step. A `reason` is required and is logged.
  - **It writes the long detailed report too** (`report`, full Markdown, replacing the old one), so an agent that has this
    tool no longer needs `update_finding_report`, which is bound to Auto and the reporter only. The report goes through the
    same rules as `update_finding_report`: `evidence_version` (from `get_finding_traffic`) is the guard, a stale one is
    refused and the report is left alone; `poe_level` with exact `evidence_quotes` decide whether the finding reaches
    "verified"; a report written without a version is saved but marked out of date, and the reply says so. A report
    written in the same call as new evidence counts as current. `evidence_version`, `poe_level` and `evidence_quotes` are
    refused without a `report`. The reply says whether the report is current, and what verification decided.
  - **An agent cannot change the triage status.** Whether a finding is confirmed, a false positive or a duplicate is a
    person's decision, made on the Findings page. A call that includes `status` is refused with an explanation (say so
    with your evidence in your report to the operator and leave the status alone; use `merge_findings` for a true
    duplicate), and nothing else in that call is applied. The first version could set the status; that was removed
    before it shipped in a build.
  - **Either id works.** `finding_id` is the standalone id from `list_findings`; `finding_node_id` is the exploration node
    id that `report_finding` and `update_finding_report` use. A node id passed as `finding_id` is refused with a hint that
    names the right argument, and two ids that disagree are refused rather than guessed.
  - **Unknown arguments are refused by name.** The first version silently ignored a field it did not have (an agent passed
    `evidence` and `poc` and got an empty change list back). Now an argument the tool does not accept, such as `report`,
    returns an error that lists what it does accept and points at `update_finding_report` for the report body.
  - **Same limits as `merge_findings` and `delete_finding`.** It works only on findings of the caller's own task (never
    inherited ones, never another task's), needs a task context (a manual chat is refused), and by default is bound to the
    planner, Auto and the main agent, not workers. `update_finding_report` is unchanged and still bound to Auto and the
    reporter.
  - The field changes are written in one transaction and mirrored onto the finding's exploration node, so `list_findings`
    and `node_detail` show them. Limits: name 200, vulnerability class 100, summary 2,000, evidence 12,000, each note
    4,000, report 300,000 characters, 200 assets; name, class, summary, evidence and report may not be blank. A change to
    the evidence or a note is reported by size, not echoed back.
  - **Rename.** At startup the old `update_finding` row is removed from the Tools list; any change you had made to its
    bindings or enabled flag is carried over to `edit_finding` first.
  - **The stored definition follows the code.** A tool's description and parameters live in the database and reach the model
    from there, but ARTEX only inserted them once and refreshed them once behind a flag, so a parameter added later (here
    `report`, `asset_ids` and the notes) was accepted by the code and never shown to the agents on an existing database.
    `edit_finding`'s definition is now refreshed from the code at every start; its bindings and enabled flag are left as
    they are. (`update_finding_report` and the other tools keep the upstream behaviour.)
  - Code: `server/finding_edit.go`, `db/findings_update.go`, registration in `server/orchestration.go`, the name in
    `intercept/target_extract.go`. Tests: `server/finding_edit_test.go`, `db/findings_update_test.go`,
    `db/findings_update_evidence_test.go`.

- **Findings page: slimmer filter bar, filters no longer tied to columns** (2026-12-04). The count panel now does the
  severity and status filtering (press a tile), so the toolbar keeps only what it cannot: Search, the **All tasks**
  filter and the **By severity** sort, which are always on screen. The severity buttons and the Status, Verification and
  Type dropdowns are removed. The Task filter used to vanish whenever the Task column was hidden in the Columns menu
  (hiding a column hid its filter); that rule is gone, so hiding a column only hides the column and never changes or
  hides a filter. Count-panel tiles stay clickable whichever columns are hidden. A saved Verification or Type filter from
  before is ignored (it would otherwise stay active with no control to clear it). This replaces the "Hiding a column
  also clears its filter" rule of the multi-select entry below; the API still accepts those filters.
  - Code: `web/src/app/(main)/function/findings/page.tsx`, `web/src/lib/finding-columns.ts` (the column-to-filter rules
    are removed), the reducer. Tests: `finding-columns.test.mjs` updated.

- **Findings page: new count panel, no Report stage, no Fixed choice** (2026-12-04).
  - **Count panel.** The seven separate cards (Total, Pending, Accepted, Critical, High, Medium, Low) are one panel: the
    total, then the same findings split two ways. "By severity" (Critical, High, Medium, Low) and "By status" (Pending,
    Confirmed, False positive, Duplicate) each show a proportional bar and a tile per value with its count and share.
    "Accepted" is gone, replaced by Confirmed. An "Other" tile appears only when some findings have a status outside the
    four (for example a Fixed set by a passed retest), so the tiles always add up to the total. Each tile is a filter
    shortcut: press it to add that value to the list's filter, press again to remove it. A tile is inert while the column
    that owns its filter is hidden, so a filter nobody can see is never switched on.
  - **Report stage removed from the UI.** The Report column, its filter ("All report stages"), the bulk "Set report
    stage" menu, the detail page's Report stage row and the Submitted/Accepted cards are gone. The detailed report text is
    unchanged. The data and API keep `report_state` (nothing in the engine changes); a saved Report filter or hidden
    "report" column from before is ignored.
  - **Fixed is no longer a status choice** (row menu, bulk menu, filter, detail page, task tab). The choices are Pending,
    Confirmed, False positive and Duplicate. A finding that already has Fixed (a passed retest sets it) keeps showing it.
  - **Backend (small, additive).** `GET /api/exploration/findings/stats` also returns `confirmed`, `duplicate` and
    `false_positive` counts. New archive snapshots record them too; a task archived before this change adds to the total
    only (it lands in "Other"). The older `submitted` and `accepted` fields are still returned.
  - Code: `web/src/components/finding-stats-panel.tsx`, `web/src/lib/finding-stats.ts` (pure, unit tested),
    `db/findings.go`, `db/task_archives.go`. Tests: `test:finding-stats`, `TestFindingStatsCountsStatuses`; the column and
    status tests were updated.

- **A reason when a finding is marked False positive** (2026-12-04). Choosing False positive (the row menu, the finding's
  detail page, the task's Findings tab, or the bulk menu on several rows) opens a dialog that asks why, for example what
  you checked that showed it is not real. The reason is optional and Cancel leaves the status as it was. Duplicate
  changes the status straight away, with no dialog. The detail page shows the reason in the status panel under Triage
  status, with Edit (or Add a reason) to change it later without changing the status.
  - **What agents see.** The reason is stored on the finding and copied onto the finding's exploration node, the copy
    agents read. `list_findings` (and `list_task_findings`) carry it as `status_note`, and `node_detail` /
    `get_task_node_detail` show it with the rest of the payload, so an agent that opens a dismissed finding sees why.
  - **What agents learn.** When the RSI lessons are on (`ARTEX_RSI_LESSONS=shadow` or `inject`; off by default), the
    negative lesson for the finding quotes the reason: `Do not re-report without new mechanics: <summary> (prior
    false_positive: <reason>)`, cut at 120 characters. A changed reason is a different lesson, so the old one is withdrawn.
    See `docs/rsi-lessons.md`.
  - **Rules.** Moving the finding to any other status clears the reason, because it explained the old verdict.
    Resubmitting the same status without a reason keeps it. A reason-only edit writes no status-change notification.
    Capped at 1000 characters. The same field exists for every status in the API, so a Duplicate set through the API can
    carry one too (and the detail page shows it); only False positive asks for it in the UI.
  - **Backend (small, additive).** Migration `0027_finding_status_note.sql` adds `findings.status_note`. `PATCH
    /api/exploration/findings/{id}` accepts `status_note` (alone, or with `status`), and the bulk status request
    accepts one `status_note` for the whole batch (`updated` also counts findings whose reason changed).
    `SetFindingStatusWithNotify` and `SetFindingStatusesWithNotify` are unchanged and call the new `...WithNoteNotify`
    variants with no reason.
  - **Tests.** Also fixed the merge tests added earlier: `DeleteTask` keeps standalone findings, so reruns on one
    database left rows that broke `TestFindingCompanyScopeFilter`; those tests now delete their own findings.
  - Code: `db/notification.go`, `db/findings.go`, `db/lessons.go`, `server/server.go`, `server/dto.go`,
    `agent/tools.go`, `web/src/components/finding-status-note-dialog.tsx`, `web/src/lib/finding-status-note.ts`.
    Tests: `db/finding_status_note_test.go`, `server/finding_status_note_test.go`,
    `agent/tools_overview_test.go`, `test:finding-status-note`.

- **Multi-select filters on the Findings list** (2026-12-02). Severity, Status, Report stage, Verification,
  Vulnerability type and Task each accept several values: a finding matches a filter when it has ANY of its values,
  and different filters are ANDed. Severity keeps its buttons (press several; "All" clears them); the others are
  dropdowns with checkboxes, a Clear button, and a search box for the long lists (types, tasks). A filter you saved
  before this change (one value) is upgraded on load. Hiding a column still clears its filter, now as a whole list.
  - **Backend (small, backward compatible).** The list, the by-task groups, the asset tree and the filtered export
    accept a parameter repeated once per value (`?status=pending&status=confirmed`). `db.FindingFilter` gains
    `SeverityAny`, `StatusAny`, `ReportStateAny`, `VerificationStatusAny`, `VulnClassAny` and `TaskIDAny`, merged with
    the existing single-value fields in `where()` (one value produces the same SQL as before; several use
    `= ANY(...)`). `findingFilterFromQuery` in `server/findings_groups.go` fills them. Repeated parameters are used
    instead of comma-splitting because a vulnerability class may contain a comma. The engine and agents do not use
    this filter, and the existing single-value callers and tests are untouched.
  - Code: `web/src/components/multi-select-filter.tsx`, `web/src/lib/multi-select.ts` (pure rules, unit tested),
    `web/src/lib/api.ts`, the Findings page and reducer, and the mock server so demo mode filters the same way.
    Tests: `db/findings_multi_filter_test.go`, `server/findings_filter_query_test.go`, `test:multi-select`.
- **Findings table: Columns menu** (2026-12-02). A "Columns" button next to Export shows or hides Severity,
  Verification, Asset, Status, Report, Task and Time. Each column that has a filter takes it with it: hiding Report
  removes the report-stage filter, hiding Status removes the status filter (and the bulk "Set status" menu), and so
  on. A filter that is active when its column is hidden is cleared, so no invisible filter can hide rows. Saved in
  the browser only.
  - Code: `web/src/lib/finding-columns.ts` (pure rules, unit tested), `web/src/hooks/use-hidden-finding-columns.ts`,
    `web/src/app/(main)/function/findings/page.tsx`, `.../_components/findings-table.tsx`. CI runs
    `test:finding-columns`.
- **Collapsible card** component (`web/src/components/collapsible-card.tsx`), used for the folded sections on the
  finding detail page.
- **Agents can merge and delete duplicate findings** (2026-12-01). New `merge_findings` and `delete_finding`
  agent tools, bound by default to the planner, Auto and main agents (not workers).
  - `merge_findings(keep_finding_id, merge_finding_ids, reason)` folds duplicates into one finding in a single
    transaction. Traffic bindings (no repeats), affected assets, evidence text (appended under a "Merged from
    duplicate finding" heading with the reason), finished retests and the goals the duplicates proved move to the
    kept finding. Its severity is raised to the highest of the group, never lowered, and its report is marked out
    of date.
  - `delete_finding(finding_id, reason)` removes one finding and reopens any goal that only it proved.
  - Both act only on the caller's own task (never inherited or other tasks' findings), need a task context and a
    reason, refuse while a retest is in progress, and log the action.
  - Why: a duplicate that got past `report_finding`'s check could not be merged at all, and only a person could
    delete it, so agents wrote a "deduplicated view" into a markdown file and the findings list stayed wrong.
  - Code: `db/findings_merge.go`, `server/finding_merge.go`, tool registration in `server/orchestration.go`, and
    the tool names added to `intercept/target_extract.go`. Tests in `db/findings_merge_test.go` and
    `server/finding_merge_test.go`.
- **Sidebar items setting** (2026-12-01). System Settings has a new "Sidebar items" card with a switch per page
  to hide it from the sidebar. The choice is stored in the browser only. Hidden pages stay reachable through
  search and direct links, and System Settings cannot be hidden, so the setting can always be undone.
  - Code: `web/src/lib/sidebar-visibility.ts` (pure logic with unit tests), `web/src/hooks/use-hidden-sidebar-items.ts`,
    `web/src/app/(main)/system/settings/sidebar-items-card.tsx`. Strings added to the `tr`, `vi` and `zh-CN` locales.
  - CI runs the new `test:sidebar-visibility` script.

### Fixed

- **Docker Desktop overlay: the sandbox runner now shares the panel's task folders** (2026-12-02).
  `docker-compose.desktop.yml` moved the panel's `/app/data` into a named volume but left the runner mounting the
  host `./data/tasks`, so on macOS the panel and the sandbox workers saw different folders. The runner now mounts
  the same `data` volume (`tasks` and `egress-audit` subpaths), and its host paths point at the volume's location
  inside Docker's VM. The `egress-audit` folder must exist in the volume before first start
  (`docker run --rm -v <project>_data:/d alpine mkdir -p /d/egress-audit`). Checked with file probes (panel to runner
  and back, and a sandbox-style bind from the VM path); not yet exercised by a sandboxed task, and not needed while
  `ARTEX_SANDBOX=off`.

### Changed

- **Finding statuses reduced to five** (2026-12-02): Pending, Confirmed, Fixed, False positive and Duplicate are
  offered in the row menu, bulk menu, status filter, finding detail page and task Findings tab. "In progress",
  "Resolved", "Ignored" and "Risk accepted" are no longer offered. Display only: the backend still accepts every
  status, agents and the retest flow still set their own, and a finding that already has a dropped status keeps
  showing it. The list lives in `web/src/lib/finding-statuses.ts`.
- **Findings list:** the "Submitted" stat card is removed.
- **Finding detail page** (2026-12-02), display only:
  - The header shows the full finding title. The severity, status, report-stage and verification badges are no
    longer repeated there, because the Status panel already shows them.
  - The Detailed report comes straight after the Digest.
  - Linked traffic is folded by default.
  - Evidence / PoC, Counterevidence and Confidence rationale move into one folded "Agent notes" card, open by default
    only while the finding has no detailed report yet. These fields are still recorded by agents and still appear in
    the task report and findings exports; only the page layout changed.
  - Vulnerability retest is now a "Retest" button in the header, with a "Retest history" dialog. The task Retests
    tab keeps its full panel.
  - The Vulnerability ID row is removed from the Status panel, since the ID is in the header.
- **System Settings shows one card per row** (2026-12-01) instead of two columns.

### Maintenance

- `ARTEX-REFERENCE.html` (a local architecture reference) is ignored by git.
