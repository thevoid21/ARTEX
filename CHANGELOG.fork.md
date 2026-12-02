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
- **Base:** upstream `main` at `b86a475` (v0.7.1 plus later commits, as of 2026-12-01).

## [Unreleased]

### Added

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

### Changed

- **System Settings shows one card per row** (2026-12-01) instead of two columns.

### Maintenance

- `ARTEX-REFERENCE.html` (a local architecture reference) is ignored by git.
