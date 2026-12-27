# ADR-037: The library index is kept on disk: a start shows it at once and scans behind it

**Status:** Accepted 2026-12-27. Implemented, covered by tests, timed on the owner's library
and running in the owner's player. **Open:** a start with cold disk caches (after a reboot) is not
timed.

## Context

The tree was slow to appear on start. The index was kept in the backend's memory only, so every
start walked all library folders again: list each folder, stat each audio file, read each cue
sheet. The metadata cache spares only the file headers. Until the walk ended the tree was empty
and the restored playlist could not find its tracks.

Timed on 21,817 tracks in 2,249 folders (NVMe, the file system already in the OS cache): the scan
takes 0.5-0.6 s. After a reboot the same walk goes to the disk and takes longer (not timed).
`GET /api/tree` is not the cause: all 2,249 folders one by one take 0.2 s.

## Options and what was rejected

- **Sending the whole tree to the page in one answer.** Rejected: the requests are not what is
  slow, and the page would hold 2 MB to show a few dozen rows.
- **Only the snapshot, scanning on Refresh.** Rejected: music added or removed while the player
  was off would not show until the user thinks of Refresh.
- **Watching the folders for changes.** Rejected: it sees nothing of what happened while the
  player was off, so a start would still need the scan.
- **A database.** Rejected: the index is read whole and written whole; a file does that.
- **JSON, as the metadata cache.** Rejected: `Track` hides from JSON the fields a stream needs,
  so it would take a second set of types.

## Decision

- Every scan ends by writing the index to `library-index.gob` beside the metadata cache (13 MB for
  the library above), through a temporary file and a rename.
- A start loads it before the server answers (20 ms for the same library), then scans in the
  background as before; the finished scan replaces the index and the page reloads the tree in place.
- A snapshot of other library folders, another DSD rate or another format number is ignored, as
  is a broken one: the start is then as it was without it.
- Until that first scan ends, a file changed or removed while the player was off is still listed
  as it was.
