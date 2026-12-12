# ADR-036: Checking for updates at start, when the user turns it on

**Status:** Accepted 2026-12-12. Implemented; not yet seen live with a newer release out (the
offer at start has not appeared on a real start yet).
Replaces the "Checking on start" rejection of [ADR-019](adr-019-check-for-updates-on-demand.md);
the rest of ADR-019 stands.

## Context

ADR-019 kept the player from calling out by itself: updates were checked only on the cloud
button's click. The owner now wants a check at start, as a switch in a Settings card (the
former Library folders card, which now holds both).

## Options and what was rejected

- **On by default.** Rejected: ADR-019's point stays, the player does not call out on its own
  unless the user said so. The switch is off until turned on.
- **The page checks on every load.** Rejected: the page reloads after every update and every
  page build, and an unauthenticated GitHub API caller has 60 requests an hour. The backend
  checks once per process start; the page only asks what that check found.
- **A per-browser switch (localStorage).** Rejected: the check runs in the backend at start,
  before any page is open, so the setting lives in `config.json`.
- **Telling "You have the latest version" at start.** Rejected: nobody asked this time, so only
  a newer version is worth a message.

## Decision

- `config.json` `checkUpdate` (default false), set by `PUT /api/settings/check-update` the moment
  the switch flips; it takes effect at the next start.
- At start, when it is on, `selfupdate.CheckAtStart` runs the same check as the button
  (`selfupdate.Check`) once, in the background. A failure is logged and nothing is shown.
- `GET /api/update/start` waits for that check and answers with the offer when it found a newer
  version, 204 otherwise. The page asks it once on load and shows the offer exactly as the
  button's answer, unless the user is already checking. Closing that offer keeps it closed in
  this browser tab (`sessionStorage`, by version) across reloads.
