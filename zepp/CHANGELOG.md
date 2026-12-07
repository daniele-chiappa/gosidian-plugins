# Changelog — gosidian-zepp

The changes of the `zepp` plugin, newest first. A tag `zepp/vX.Y.Z`
publishes `ghcr.io/daniele-chiappa/gosidian-zepp:X.Y.Z`, and its release
notes are its section here.

## [Unreleased]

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
