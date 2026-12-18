# Changelog — gosidian-gesto

The changes of the `gesto` plugin, newest first. A tag `gesto/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-gesto:X.Y.Z`, and its release
notes are its section here.

## [Unreleased]

## [0.1.2] — 2026-12-18

The image built again with Alpine's security fixes; nothing changes in the
code or for gosidian. The manifest is the same but for the version.

### Security
- **BusyBox** 1.37.0-r32 → 1.37.0-r35 (CVE-2026-124747, high): its
  `wget`, resuming a download from an FTP server, could overflow a buffer
  on the size the server gives; the plugin never runs `wget`.
  r34 is in it too (CVE-2026-38753 and CVE-2026-38754, low): a crafted
  script could crash its `awk` or its `ash`.

## [0.1.1] — 2026-12-14

The first image of the plugin. 0.1.0's tag stopped at the release
workflow's check: its sample exercise gave its phases no duration, which
Gesto 0.1.0 asks for (`seconds`, or a `tempo`). The plugin is 0.1.0's but
for the version; 0.1.0, below, comes out with it.

### Fixed
- **The release workflow's sample exercise** has the phases' `seconds`
  and `kind`, as Gesto 0.1.0 validates it.

## [0.1.0] — 2026-12-14

Tagged but not published: it came out with 0.1.1, above.

The first release: [Gesto](https://github.com/daniele-chiappa/gesto)'s
exercises for gosidian's agents, and its viewer as the app of the notes
`type: gesto`. It builds on the image `ghcr.io/daniele-chiappa/gesto`
0.1.0. The app needs gosidian v2.188.0 or later; the note's picture as an
attachment v2.189.0; the exercise played inside the note v2.190.0.

### Added
- **The tools** `catalog`, `validate`, `render` and `exercise`
  (`gesto_<tool>`, `read`): what an exercise can name, the report on one
  (errors with their place; each pose's balance, contacts and joint loads;
  the phases' timing; the muscles at work, also in wger's and
  free-exercise-db's names), a PNG sheet of its moments and views, and a
  note of Gesto's library. `render` takes a `palette`, a `theme`, a `look`
  (skin or muscles) and a `pick` (a muscle or group picked out).
- **The note's picture**: `preview` (`write`) draws one row of the poses
  and gives it back as `<name>.png`. gosidian keeps it among the project's
  attachments and rewrites the result's `line` as its link, which goes at
  the top of the note.
- **Any body**: `validate`, `render` and `preview` take a `build` (height
  in metres, weight in kilograms, muscle 0..1, and the proportions of
  `shape`), and the report gives the body's height.
- **The app** at `/app/`: with `GESTO_PUBLIC_URL` the manifest offers it
  for the notes `type: gesto`, through the bridge `block/1`. It plays the
  note's ```` ```gesto ```` block and is its editor: IK handles, joints
  within their limits, phases, tempo, reps, contacts, equipment, poses from
  a library, undo and redo. Each change rewrites only its own entry of the
  block, saved on the note's etag. `view=inline` plays the body alone
  inside the note, and gosidian's bar under it opens the editor.
- **The «Corpo» tab**: one person's build for every exercise, or from
  three photos (MediaPipe in the browser; the photos never leave the page,
  the skin stays in the browser, only the numbers go into a note).
- Renders on Mesa's lavapipe, with no GPU; `GESTO_RENDERS` of them at once.
