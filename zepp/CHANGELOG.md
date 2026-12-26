# Changelog — gosidian-zepp

The changes of the `zepp` plugin, newest first. A tag `zepp/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-zepp:X.Y.Z`, and its release
notes are its section here.

## [0.6.0] — 2026-12-26

The manifest is the same but for the version.

### Changed
- **A 0 nobody measured is no longer written as 0.** On a day the watch
  stayed off the wrist Zepp's summary may be there all the same, with 0
  steps: `zepp.day` wrote "0 steps" in the diary, the app drew the 0 and
  counted it in its averages, and `get_training_context` gave it to the
  agents. A 0 of steps or load now stays only on a day the watch was worn
  at least 12 hours (`min_worn_hours` in `zepp.periods`), else the value is
  missing: `null` in the reads, no field and no text in the notes, a gap in
  the app. A 0 of resting heart rate, HRV, their baselines, stress or a
  sleep's score, which have no 0, is always missing, in the averages of
  weeks and months too.
- `zepp.periods` left out every 0 of steps: the one of a day worn long
  enough is a measure, is written, and counts in the averages.
- A workout without its time has no `workout_min` and no "0 min".

The notes `zepp.periods` writes lose the old zeros when a run writes them
again (whole: with `frontmatter_merge` gosidian keeps the old key); a
diary's section, which `zepp.day` adds once, stays as it was written.

## [0.5.2] — 2026-12-26

The manifest is the same but for the version.

### Fixed
- A first sync stopped while it looked for the account's region (its time
  over, a canceled run) left the last one tried as the account's, and every
  sync after it asked the wrong region: the next one looks again.
- `zepp.periods` over many days with many naps (more than 100 sleep
  sessions, naps counted) left the oldest nights without bedtime, wake time
  and awakenings.

## [0.5.1] — 2026-12-24

ZeppBridge 3.4.1 in place of 3.4.0. Its library has a new schema (v63
over v60), which the plugin upgrades by itself at its first start, as
0.5.0 does (2 s on our test library, no network). `get_baselines` and
`get_metric_series` take two more metrics, so the manifest changes:
accept it again (`gosidian plugin accept --pending`).

Copy the volume `/data` before the update: 0.5.0 does not read the new
schema, so going back needs the library as it was.

### Changed
- **ZeppBridge 3.4.0 → 3.4.1**:
  - the packed heart rate of Zepp's cloud is read when its base64 has no
    `=` padding (ZeppBridge#186, which we reported). On the account we
    try it with, the stream still fails: that day's items have shapes
    ZeppBridge does not read yet (a last character with bits past the
    byte, a reading of two bytes), so the sync stays `partial`;
  - the resting heart rate is the one the Zepp app shows on its home
    screen and the watch, and readiness goes on the watch's day: the
    upgrade parses the stored answers again;
  - body composition keeps more of the fields of the official API and of
    the scales (muscle mass, protein ratio) and drops values out of a
    plausible range; a stationary bike no longer has an absurd distance
    and pace;
  - `get_baselines` and `get_metric_series` take `sleep_hrv` and
    `sleep_rhr`, the night's HRV and resting heart rate.
- 3.4.1's import of strength sessions from 训记 (Xunji), with a key saved
  in ZeppBridge's desktop app, and its training plans by heart-rate zone
  are writes: the plugin gives the agents none.

### Fixed
- **English**: ZeppBridge's message on a stream's items it could not read
  is in English reason by reason, a reading of more than one byte
  included; a message with that reason stayed in Chinese.
- **English**: every text of `get_data_health` comes in English. A stream's
  days without data, the names of VO2max and seven more metrics and the
  actions it suggests stayed in Chinese.

## [0.5.0] — 2026-12-17

ZeppBridge 3.4.0 in place of 3.2.1, and its four analyses as reads for
the agents. Its library has a new schema (v60 over v53), which the plugin
upgrades by itself at its first start, in seconds and with no network.
The manifest gains the four reads and changes its version: accept it again
(`gosidian plugin accept --pending`).

Copy the volume `/data` before the update: 0.4.2 does not read the new
schema, so going back needs the library as it was.

### Added
- **ZeppBridge's four analyses**, worked out from the library with no
  network, `read` like the others:
  - `get_strength_progress`: per exercise, each session's heaviest weight,
    reps, volume, an estimated 1RM and the personal records; per week, the
    sets and volume of each muscle group;
  - `get_route_comparison`: the workouts on one route against each other,
    with no coordinates;
  - `get_heart_rate_zone_weeks`: the weeks' seconds in each heart-rate
    zone, with the zone model the user chose in ZeppBridge's desktop app
    (the plugin cannot choose one: without it, `zone_model_not_chosen`);
  - `get_period_comparison`: two periods' workouts, sleep, recovery and
    activity, with their coverage, by default the last 28 days against the
    28 before.
- **The library upgraded at the start**: a library an older ZeppBridge
  wrote is read by 3.4.0 only after `zeppbridge-cli reprocess`, which
  parses its stored answers again (680 in 2 s on our test library). The
  plugin runs it when it starts and finds the library behind, and again
  when `sync_status` does; until then the reads answer `schema_mismatch`.

### Changed
- **ZeppBridge 3.2.1 → 3.4.0**:
  - `lastCloudSyncAt` of `sync_status` moves with every sync, now with
    `lastCloudSyncOutcome` (`ok`, `partial`): with 3.2.1 only ZeppBridge's
    desktop app wrote it, and it stayed at the library's first fill.
  - Fixes to the data: a strength set's weight is no longer ten times too
    high, a day's food totals are no longer overwritten by one entry's and
    every food of an entry is listed, the night's oxygen desaturation index
    goes on the local day, blood oxygen samples stay when a day is synced
    again, a day without sleep takes the resting heart rate the watch
    measured, and cloud code 222 is free training. Workouts edited in the
    Zepp app in the last 30 days are fetched again at a sync.
- **`sync_status`'s note**: the states of a stream are ZeppBridge's, which
  3.4.0 reports differently; the note no longer says that an empty answer
  counts as a failed parse.

### Fixed
- **English**: 3.4.0's new texts come in English, as the others do: a
  partial sync, a stream's answer it could not decode, an unknown section
  of `get_workout_series`, and `get_food_data`'s note, which gained
  `detailCoverage`.

### Known issues
- **The `heart_rate` stream** fails with 3.4.0 on accounts whose answers
  carry `heartRateData` in a form it does not read. Their syncs end
  `partial`: the other streams are written, and the nights keep their heart
  rate, which comes with the sleep. Reported as
  [ZeppBridge#186](https://github.com/lingcang728/ZeppBridge/issues/186) and
  fixed on its main branch, for the release after 3.4.1.

## [0.4.2] — 2026-12-14

The image built again with Go 1.27.5, for its security fixes; nothing
changes in the code or for gosidian. The manifest is the same but for the
version.

### Security
- **Go** 1.27.4 → 1.27.5, which compiles the server: GO-2026-7037 and
  GO-2026-7039 (allocations and memory in the parsing of media types and
  of `mime/multipart`'s headers), GO-2026-7038 (`encoding/json`'s memory
  on errors), GO-2026-7049 (an HTTPS proxy's HTTP/2 connection pooled
  under the target's authority), GO-2026-7051 (CPU in IDNA) and
  GO-2026-7052 (CPU in `httputil.ReverseProxy` with many trailers). The
  Dockerfile names `golang:1.27.5-alpine3.24`, on Alpine 3.24 as before,
  instead of `golang:1.27.4-alpine` (`golang:1.27-alpine` moved to 1.27.5
  on 2026-12-08, and to Alpine 3.25 with it); Dependabot moves it after
  its two weeks.

## [0.4.1] — 2026-12-13

The first public release after 0.3.1, so 0.4.0, below, comes out with
it: the account from gosidian's Settings, which needs gosidian v2.182.0
or later. The manifest declares the settings, so its SHA changes from
0.3.1's: accept it again (`gosidian plugin accept --pending`). Over 0.4.0
the image is built again, with Debian's security fixes, and Go is named
by its patch release; the code and the manifest are 0.4.0's but for the
version.

### Added
- **The account's settings, from gosidian's Settings** (0.4.0): the App
  Token, the user ID and the region, saved in the plugin's volume and used
  by the next sync, with no new container. The details are under 0.4.0.

### Security
- **libdbus** 1.16.2-2 → 1.16.6-0+deb13u1 (CVE-2026-120749, high), which
  ZeppBridge's programs link, and **glibc** 2.41-12+deb13u5 →
  2.41-12+deb13u6 (CVE-2026-100290, high): the Dockerfile runs
  `apt-get upgrade`, since `debian:trixie-slim` lags Debian's security
  updates.
- Debian has no fix yet for its **sqlite3** (CVE-2026-119373,
  CVE-2026-119374 and CVE-2026-119379): a release will take it when it
  comes.

### Changed
- **Go** stays 1.27.4 for the server: the Dockerfile names
  `golang:1.27.4-alpine` instead of `golang:1.27-alpine`, which became
  Go 1.27.5 on 2026-12-08; Dependabot moves it after its two weeks.

## [0.4.0] — 2026-12-07

Tagged but not published: it came out with 0.4.1, above.

The account from gosidian's Settings: the App Token, the user ID and the
region, saved in the plugin and used by the next sync, with no new
container. The tab needs gosidian v2.182.0 or later. The manifest
declares its settings, so its SHA changes: accept it again
(`gosidian plugin accept --pending`).

### Added
- **The account's settings, from gosidian's Settings**: the manifest
  declares `settings` (the App Token, a secret; the user ID; the region)
  and three internal tools that read, save and check them, which only
  gosidian calls; gosidian draws them as the plugin's tab, for the owner.
  They are saved in the plugin's volume (`gosidian-zepp-account.json`,
  600), as a list of accounts with one for now, and win over the
  environment's; the next sync uses them, with no new container. A new
  user or region drops `auth.json`, which the sync writes again. The
  region is one of the hosts the manifest declares, so a save never
  reaches a host gosidian was not told of. Check probes a day's summary at
  the account's region and imports nothing. The token is never read back.

## [0.3.1] — 2026-12-07

The plugin's first public release: the versions before it were not
published, so this section says all it does. It syncs a Zepp or Amazfit
watch's data with ZeppBridge 3.2.1 and gives it to gosidian's agents, to
its pipelines and to a note's page. The plugin needs gosidian v2.180.0 or
later for the page of a note `type: zepp` (the bridge `tools/1`).

### Added

- The plugin: a library of ZeppBridge 3.2.1, synced from Zepp by the node
  `zepp.sync` with the account's App Token (incremental, or the days back),
  and read through ZeppBridge's MCP server as 16 tools of the agents
  (training context, athlete profile, workouts, metrics, baselines, sleep,
  food, life events, data health, training plans) and the node
  `zepp.read`, plus `sync_status`.
- The first sync writes ZeppBridge's `auth.json` from `ZEPP_USER_ID`, and
  finds the account's region when `ZEPP_REGION_HOST` is not set.
- Only the sync gets the token; the reads get neither the token nor
  ZeppBridge's tools that write or reach the network. A workout's GPS route
  stays in unless `ZEPP_ROUTES=true`; `ZEPP_PROJECTS` limits the projects
  it answers.
- The app of the notes `type: zepp` (`ZEPP_PUBLIC_URL`, gosidian's bridge
  `tools/1`): the latest values, their trends and
  the workouts, in Italian or English, as the note's frontmatter asks
  (`days`, `sections`, `metrics`), its references at `/app/about`. The
  page bundles no library and makes no request of its own.
- The node `zepp.day`: a day's note of the watch for a diary, in Italian
  or English: the night that ended that morning against the user's
  baselines, and the day before, its steps, stress, load and workouts.
- The node `zepp.periods`: the weeks or the months that end with the
  current one, each with the average, the least and the greatest of sleep,
  readiness, resting heart rate, night HRV, steps and stress over its
  measured days, the difference from the period before, the load and the
  workouts, with the fields and the text of a note for a database of
  periods; `skip_empty` leaves out the periods without a measured day.
- `zepp.periods` writes the days too (`by: day`): the night with its
  times, awakenings and minutes awake, readiness, resting heart rate and
  HRV against the user's baselines, the day's activity, the minutes the
  watch was worn, the workouts. A week or a month gets the average bedtime
  and wake-up and how much they vary, the minutes awake and the
  awakenings, the workouts' minutes by kind, the load only when there was
  any.
- Steps and stress count only on the days over and worn at least
  `min_worn_hours` (12): the minutes worn are estimated from the
  heart-rate samples, cached for the days settled; 0 steps is no measure.
  The fields are in minutes (`sleep_min` replaces `sleep_hours`).
- ZeppBridge's units (`步`) and its texts the plugin knows come in
  English, in every read and in a sync's report: the labels and notes of
  `get_data_health`, why `get_workout_insight` has no insight for a
  workout or makes no comparison, why a section of `get_workout_series`
  is empty, the notes of `get_athlete_profile`, `list_life_events`,
  `get_training_plan` and `get_food_data`, the streams' messages (an
  empty answer from Zepp's cloud said as such, "nothing new since the
  last sync"), the errors; another message in Chinese says so.
  `sync_status` says that a stream's failed parse is its last answer,
  not its records.
- ZeppBridge's fixed texts in Chinese (`missingValues`, `time`, the notes
  of `get_training_context`) come in English.
- What a workout did not measure comes as null, as the tools promise:
  the distance of 0 of a workout indoors, without GPS, and Zepp's
  altitude of -200 m. A sample's distance at the start stays 0.
