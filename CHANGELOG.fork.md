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
