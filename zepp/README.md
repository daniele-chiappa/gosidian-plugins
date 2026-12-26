# gosidian-zepp

A gosidian plugin for the health and training data of a Zepp or Amazfit
watch: sleep, readiness, resting heart rate, HRV, stress, steps, workouts,
food intake. It keeps a library of
[ZeppBridge](https://github.com/lingcang728/ZeppBridge), which its node
`zepp.sync` fills from Zepp's cloud, and reads it through ZeppBridge's own
MCP server: its reads become tools of the agents of the projects the
plugin is exposed in (`zepp_get_training_context`, `zepp_get_baselines`…),
and a node of the pipelines (`zepp.read`).

ZeppBridge is an independent open-source project (MIT), not a product of
Zepp. The plugin uses its command line and MCP server as they come in its
release, unmodified: the library is the one its desktop app keeps, so one
can be copied to the other.

## How it works

- **The sync** runs `zeppbridge-cli sync` with the account's **App Token**
  (ZeppBridge's *advanced data* connection), which only the sync gets. It
  talks to Zepp's API hosts alone (`api-mifit*.zepp.com`,
  `api-mifit*.huami.com`), nothing else. The first one writes
  ZeppBridge's `auth.json` (the user ID and the region's host); without
  `ZEPP_REGION_HOST` it tries Zepp's regions, Europe's first, with a probe
  that imports nothing, until one takes the token.
- **The reads** go to one `zeppbridge-mcp` process over stdio, started
  when first needed, which opens the library read-only. It gets neither
  the token nor the network's tools: ZeppBridge's tools that write (notes,
  injuries, races, training plans) or reach the network (`sync_now`,
  `publish_training_plan`) are not offered.
- The tools keep ZeppBridge's schemas (their limits and lists of metrics),
  with descriptions in English where ZeppBridge writes Chinese, and its
  contract: a missing value is `null`, never `0`; days are the user's local
  days, a night belongs to the day the user woke up. A workout's GPS route
  is not given out unless `ZEPP_ROUTES=true`.
- **A 0 nobody measured is missing.** Zepp's summary of a day is there also
  when the watch stayed in a drawer, all zeros. In `get_training_context`,
  and in all that is made of it (`zepp.day`, `zepp.periods`, the app), a 0
  of steps or load stays only when the watch was worn 12 hours that day
  (`min_worn_hours` in `zepp.periods`), estimated from its heart-rate
  samples; else it is `null`. A 0 of what has no 0 (resting heart rate,
  HRV, their baselines, stress, a sleep's score) is always `null`. The
  stored values (`get_metric_series`, `get_metric_records`) and
  ZeppBridge's own analyses (`get_baselines`, `get_period_comparison`)
  are as ZeppBridge gives them.

## The tools

All `read`, for the agents of a project the owner exposes the plugin in
(`gosidian plugin expose zepp <project>`):

| Tool | |
|---|---|
| `get_training_context` | the place to start: recent days (readiness, resting heart rate and HRV against their baselines, stress, load, steps, sleep), the workouts, the active plan, the life events |
| `get_athlete_profile` | heart-rate zones, thresholds, VO2max, height and weight, personal bests, injuries, races, shoes |
| `list_workouts`, `get_workout_detail`, `get_workout_insight`, `get_workout_series` | the workouts, one in detail, against the user's baseline, its samples, splits, laps, climbs or strength sets |
| `list_available_metrics`, `get_metric_series`, `get_metric_records`, `get_baselines` | the metrics, a per-day series, the stored values, the user's own norm |
| `list_sleep_sessions`, `get_sleep_detail` | the nights, one in detail |
| `get_food_data` | the food logged in Zepp: daily calories and macros, the entries |
| `list_life_events`, `get_data_health`, `get_training_plan` | the events recorded in ZeppBridge, the library's coverage, the training plans |
| `get_strength_progress`, `get_route_comparison`, `get_heart_rate_zone_weeks`, `get_period_comparison` | ZeppBridge's analyses: strength progress and records per exercise and muscle group, the workouts on one route, the weeks' heart-rate zones (with a zone model chosen in ZeppBridge's desktop app), two periods compared |
| `sync_status` | when the library was last synced, and how it went |

## The nodes

**`zepp.sync`**: pulls the watch's data from Zepp into the library.

| Setting | | |
|---|---|---|
| `mode` | `incremental` | what changed since the last sync; `history`: the days back, to fill a library |
| `days` | 90 | `history`: the days back, 1 to 3650 |
| `max_chunks` | 24 | `history`: the most chunks of a run; the next run goes on |

Output: ZeppBridge's report (`recordsWritten`, `streams`, …) with
`status`: `ok`, `partial` (a stream failed; what was written stays) or
`busy` (another sync held the library: the next run catches up). A token
Zepp refuses fails the node, with what to do.

**`zepp.day`**: a day's note of the watch, in markdown, for a diary: the
night that ended that morning (sleep, its stages and score, readiness,
resting heart rate and night HRV against the user's baselines) and the day
before (steps, stress, load, workouts). What the watch did not measure is
not written: `0 steps` appears only for a day it was worn 12 hours.

| Setting | | |
|---|---|---|
| `date` | today | the day, `YYYY-MM-DD`, in the plugin's `TZ` |
| `lang` | `it` | `it` or `en` |
| `heading` | `Dati dell'orologio` / `Watch data` | the heading |
| `level` | 2 | the heading's level |

Output: `date`, `markdown`, and the rows it read (`night`, `yesterday`,
`workouts`). A morning pipeline that adds it to the day's note once:
it runs by itself at 07:30, an agent may start it earlier (the user up
before then), and a run that finds the section already there does
nothing, not even the sync:

```yaml
trigger: {on: schedule, every: "day 07:30"}
nodes:
  - id: today
    use: starlark
    with:
      code: |
        output = {"date": ctx["run"]["created"][:10]}
  - id: note
    use: note.read
    with: {path: "diary/{{ today.date }}.md"}
    on_error: continue          # no note yet: the write makes it
  - id: needed
    use: starlark
    with:
      input: {body: "{{ note.body }}"}
      code: |
        output = {"write": "## Watch data" not in (input.get("body") or "")}
  - id: sync
    use: zepp.sync
    when: "{{ needed.write }}"
  - id: day
    use: zepp.day
    when: "{{ needed.write }}"
    with: {date: "{{ today.date }}", lang: en}
  - id: diary
    use: note.write
    when: "{{ needed.write }}"
    with:
      path: "diary/{{ today.date }}.md"
      mode: append
      body: "{{ day.markdown }}"
```

**`zepp.periods`**: the days, the weeks (Monday to Sunday) or the months
that end with the current one, each with the fields and the text of a note
for a database of them.

- **A day**: the night that ended that morning (sleep, from when to when,
  score, deep sleep and REM, minutes awake, awakenings), readiness, resting
  heart rate and night HRV against the user's baselines (or how many days
  of readings a baseline still lacks), the day's steps, stress and load,
  the minutes the watch was worn, the workouts with their time, duration,
  distance and average heart rate.
- **A week or a month**: the average, the least and the greatest of each
  value over the days that have one, how many days have one, and the
  difference from the period before; the average bedtime and wake-up time
  and how much they vary; the load (when there was any) and the workouts,
  their minutes by kind.
- **What counts**: a value nobody measured is left out, never 0: 0 steps
  is a measure only on a day worn at least `min_worn_hours`, on another the
  watch was off. The minutes worn are estimated
  from the heart-rate samples (a gap up to ten minutes between two was
  worn); a day that is over and was worn less than `min_worn_hours` is
  `partial`: its steps and stress stay out of the averages, its night
  counts. The minutes of the days settled are cached in the volume
  (`gosidian-zepp-wear.json`); a history sync forgets them.
- The values are those of `get_training_context`, which reaches 90 days
  back: the periods that start earlier are left out, and a database keeps
  the older ones as notes.

| Setting | | |
|---|---|---|
| `by` | `week` | `day`, `week` or `month` |
| `count` | 1 | how many periods, the current one the last (1 to 90) |
| `lang` | `it` | `it` or `en`: the titles and the text |
| `min_worn_hours` | 12 | a day over and worn less is partial, and its 0 steps no measure |
| `skip_empty` | false | leave out the periods without a measured day |

Output: `periods`, each with `id` (`2026-12-04`, `2026-W49`, `2026-12`),
`title`, `start`, `end`, `complete`, `frontmatter` and `markdown`;
`left_out` and `empty` name the periods it did not give. The fields are in
minutes (`sleep_min`, `deep_min`, `rem_min`, `awake_min`, `worn_min`,
`workout_min`), the times of day as text (`bedtime`, `wake_time`); a day
has `night`, `partial`, `rhr_base` and `hrv_base`, a period `nights`,
`active_days`, `partial_days`, `bedtime_spread` and `wake_spread`, and the
`_min` and `_max` of readiness, resting heart rate and HRV. A pipeline that
writes them as the rows of a database:

```yaml
nodes:
  - id: days
    use: zepp.periods
    with: {by: day, count: 2, skip_empty: true, lang: en}
  - id: day_notes
    use: note.write
    each: "{{ days.periods }}"
    with:
      path: "watch/days/{{ item.id }}.md"
      title: "{{ item.title }}"
      frontmatter: "{{ item.frontmatter }}"
      body: "{{ item.markdown }}"
```

Written like this, a note's frontmatter is the one of the last run: a
field that is no longer there (a 0 that was no measure) leaves the note.
With `frontmatter_merge`, or `mode: append`, gosidian keeps the keys it is
not given, the old 0 among them: write these notes whole.

A diary can then show the day's note with an embed,
`![[watch/days/2026-12-04]]`, which shows it as it is when the night came
in late and the pipeline wrote it again.

**`zepp.read`**: one of the reads above, `tool` and its `arguments`:

```yaml
trigger: {on: schedule, every: "day 07:30"}
nodes:
  - id: sync
    use: zepp.sync
  - id: today
    use: zepp.read
    with:
      tool: get_training_context
      arguments: {days: 7}
```

## The app

With `ZEPP_PUBLIC_URL` the plugin offers an app for the notes `type:
zepp`: gosidian opens it from **Open in the editor**, in a window of its
own, and the page shows the latest values (sleep with its stages and
score, resting heart rate and night HRV against the user's baseline,
readiness, steps, stress), their trends over the window, and the
workouts, in Italian or English as gosidian's web UI is. Its data come
through the window (gosidian's bridge `tools/1`):
the window calls the plugin's read tools in the note's project with the
rights of whoever is logged in, and the page holds no credentials and
makes no request of its own (`connect-src 'none'`). The plugin must be
exposed in the note's project, as for the agents.

The note's frontmatter says what to show:

```yaml
---
type: zepp
days: 28                      # 1 to 90
sections: [latest, trends, workouts]
metrics: [sleepMinutes, restingHr, sleepHrv, readiness, steps, stress]
---
```

`metrics` takes `readiness`, `sleepMinutes`, `sleepScore`, `restingHr`,
`sleepHrv`, `steps`, `stress`, `trainingLoad`. A day without a value is a
gap in the line, never a zero.

## Running it

```yaml
services:
  zepp:
    image: ghcr.io/daniele-chiappa/gosidian-zepp:0.6.0
    restart: unless-stopped
    env_file: [zepp.env]          # ZEPPBRIDGE_APP_TOKEN, ZEPP_USER_ID
    environment:
      GOSIDIAN_PLUGIN_TOKEN: ${ZEPP_TOKEN:?}
      TZ: Europe/Rome
      ZEPP_PROJECTS: health
    volumes: ["zepp-data:/data"]
    read_only: true
    tmpfs: ["/tmp:size=64m"]
    mem_limit: 256m
volumes:
  zepp-data:
```

and in gosidian's `config.toml`:

```toml
[[pipelines.plugins]]
name = "zepp"
url = "http://zepp:8000/mcp"
token_secret = "zepp-token"
timeout = "20m"
```

**The App Token** is the one ZeppBridge's sign-in collects: sign in at
`https://watchface.zepp.com/` with the Zepp account's email or phone and
password, then read `apptoken` and `userid` in the browser's developer
tools (cookies or local storage). A Zepp account signed in with Google,
Apple or another provider has no password for it. Keep the token in a file
only the container's owner reads, never in the compose file: anyone who
can reach the Docker daemon reads a container's environment.

**The account in gosidian's Settings** (gosidian v2.182.0 or later): the
owner finds a tab of the plugin's in **Settings**, with the App Token, the
user ID and the region, and **Check**, which probes a day's summary at the
account's region. What is saved goes to the volume
(`gosidian-zepp-account.json`, 600) and wins over the variables below;
the next sync uses it, with no new container. The token is never shown
again, only whether one is saved.

| Variable | Default | |
|---|---|---|
| `GOSIDIAN_PLUGIN_TOKEN` | empty | the bearer token gosidian sends; empty: none |
| `ZEPPBRIDGE_APP_TOKEN` | empty | the account's App Token, for the sync; empty: the library is read, not synced |
| `ZEPP_USER_ID` | empty | the account's user ID, for the first sync's `auth.json` |
| `ZEPP_REGION_HOST` | empty | the account's API host, `https://api-mifit-de2.huami.com`; empty: the first sync finds it |
| `TZ` | UTC | the time zone of the library's days: set it, or a reading of 00:30 goes to the day before |
| `ZEPP_PROJECTS` | empty | the only projects whose calls it answers, comma-separated; empty: any gosidian calls it for |
| `ZEPP_ROUTES` | `false` | give out a workout's GPS route (`get_workout_series`, section `route`) |
| `ZEPP_SYNC_TIMEOUT` | 900 | seconds a sync may take |
| `ZEPP_CALL_TIMEOUT` | 60 | seconds a read may take |
| `ZEPP_PUBLIC_URL` | empty | the address the browsers reach the plugin at: with it, the app; its page is at `/app/` |
| `ZEPP_ALT_URLS` | empty | other addresses of the plugin, comma-separated, at most 4, for a gosidian reached more than one way |
| `ZEPP_FRAME_ANCESTORS` | empty | gosidian's origins, comma-separated, the only pages that may frame the app: required with `ZEPP_PUBLIC_URL` |
| `ZEPP_APP_TITLE` | `Orologio` | the app's title in gosidian's windows |
| `ZEPPBRIDGE_DATA_DIR` | `/data` | the library: `zepp.db`, `auth.json` |
| `ZEPP_NAME` | `zepp` | the name gosidian registers it with |
| `PORT` | 8000 | MCP at `/mcp`, `GET /health` without a token |

The library is a plain SQLite file in the volume, as ZeppBridge keeps it:
the volume is the data. The image runs as uid 65532 and writes nothing but
the volume.

## Tests

```bash
sh zepp/scripts/test.sh
```

vet, gofmt and the tests with the race detector, in `golang:alpine`, then
the page's types, tests and build in the Node of the Dockerfile. The test
binary stands in for `zeppbridge-mcp` (with the tools of ZeppBridge 3.4.1
in `testdata`) and for `zeppbridge-cli`: neither ZeppBridge nor the
network is needed.

## Licenses

The plugin is MIT. ZeppBridge's programs in the image are MIT, with the
notices of their release; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md),
in the image under `/licenses`.
