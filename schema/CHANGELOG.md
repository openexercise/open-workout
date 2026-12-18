# Open Workout Schema: changes

`v0` is a draft: it may change, and every change is listed here. `v1` freezes when the first
outside app writes OWS in production (`docs/platform.md`); after that changes are additive, through
RFCs in `openexercise/open-workout`.

## v0

- 2026-12-18: a routine row's `progression` takes more of a program slot's rule vocabulary: `type`
  `increment_table` with `bands` (the row's last set is done for as many reps as possible, and the band
  its reps reach gives the increment), and on `linear`, `success` (`all_sets`, the default, or
  `total_reps` with `reps`). A row's rule now counts a session only when every planned set reached its
  reps at the session's heaviest working weight: a lighter set is a short session (`routine.json`
  `rule`, SPEC section 5). Additive for documents; a reader that doesn't know the new members SHOULD
  treat the rule as absent.

- 2026-12-10: **0.3. Breaking** for routines (decided 2026-12-10, before any outside app writes them): a
  routine row's `exercise_id` and `name` become `exercise: {id, name}`, as a workout entry names its
  exercise; its numeric `load` and `unit` become a `load` object (`workout.json#/$defs/load`); its and a
  program slot's `rest_seconds` become `rest_s`, as every other duration is named; and a routine's `source`
  (the program it was copied from) becomes `from_program`, since `source` is provenance everywhere else. A
  reader SHOULD still read the old names until v1 (SPEC section 5). Additive: a load's `assist` (true when
  the weight helps, an assisted pull-up's counterweight; never counted toward the heaviest lifted), and
  `source.kind` `a2a` (an agent over A2A) and `device` (a watch or scale on its own), the same `source` an
  Open Food Log meal carries (OFL 0.5). Supersets stay out of v0 (SPEC section 9).

- 2026-12-10: the API core's IDs drop `format: uuid` (path IDs, `entry_id`, an undo's `id`), since the
  schemas call IDs opaque. Responses are unchanged.

- 2026-12-10: SPEC section 8 says the schemas validate producers: a reader MUST NOT reject a document for
  a member or enum value it doesn't know, nor validate a later version's document against its own
  schemas. Clarifies the reader rule; no schema changes.

- 2026-12-10: the API core's header and description name the reference implementation Health by Mighty
  instead of Lifterclub, as does the reference server's own API document (`api/v1.yaml`). The core's routes and
  schemas are unchanged.
- 2026-12-10: the reference server's own text in the MCP profile names it Health by Mighty instead of
  Lifterclub (`extension_instructions` and the Lifterclub-profile tool descriptions, and the profile's
  README). The core's instructions, tools and input schemas are unchanged.
- 2026-12-09: 0.2's values can be changed after logging. The MCP profile's `log_workout` takes
  `totals` and each set's `steps` and `completed_at` (RFC 3339), as does `add_sets`; `update_entry`
  changes a workout's `paused_s` and `totals` (an empty object clears them) and a set's `steps` and
  `completed_at`. The API core's `PATCH` of a workout and a set takes the same. Optional arguments only,
  so a client that never sends them is unaffected; a server checked against the earlier profile sees the
  input schemas differ. Additive.
- 2026-11-18: **0.2** (#30 to #34). A workout gains `routine` (`{id, name}`, the routine it was
  started from: a label, like `program`), `paused_s` (seconds paused between `started_at` and
  `ended_at`) and `totals` (a device's duration, calories and average heart rate for the whole
  session, with `reported_by`; never added to set values). A set gains `steps` (that set's, never a
  day's) and `completed_at` (when it was done; listed in `estimates` when worked out). The API
  core's workout write accepts all five. Additive.
- 2026-11-13: the MCP profile's `log_workout` names a real catalogue ID in its `exercise_id`
  example, `oec:barbell-bench-press` (it said `oec:bench-press`, which the catalogue renamed). The
  input schema's wording changed, not its shape, but conformance compares descriptions too, so a
  server checked against the earlier profile sees the difference.
- 2026-11-13: **0.1**, the first numbered version, with a prose specification (`v0/SPEC.md`): what
  the members mean, identity (including `previous_ids` renames and that a server mints no `oec:`
  IDs), and how documents change. Workouts, routines, programs and logs gain `ows_version`
  (`MAJOR.MINOR`; a document without one is 0.0). Workouts, entries, sets, routines, routine rows,
  programs, days and slots allow `x-<vendor>-…` extension members, which readers ignore. A minor
  version only adds; a reader keeps what it can't fully read, ignoring unknown members and treating
  unknown enum values as unknown; validators use the schemas at their `$id`, the latest 0.x.
  Additive.
- 2026-11-12: The API core holds Open Workout alone. A write's `summary`, `new_records`,
  `parse_method` and `warnings`, a delete's `records_changed` and `summary`, and a list's `totals`
  and `summary` were required of every server and are now the reference server's own, with the
  personal records and totals behind them; so are the sentence parser's and photo error codes
  (`nothing_to_log`, `parse_unsure`, `photo_unread`) and warnings, and its notes in the prose. A
  problem's `code` in the core is one of `invalid_input`, `consent_required`, `exercise_ambiguous`,
  `not_found`, `undo_unavailable`, `rate_limited`, `idempotency_conflict`, `unauthenticated` and
  `internal_error`. Breaking for a client that relied on those members from any server; the
  reference server still sends them.
- 2026-11-12: The API core's workout write takes what an OWS workout document holds, so an app
  can post one as it is: a set's `type` (all six, where only `warmup` could be written), a load
  as `{value, unit}` beside the plain number, an entry's `exercise` `{id, name}` and `text`,
  `estimates` as JSON pointers (a set or a value in one, a set's `/load/unit`, `/started_at`), and
  `source.external_id`. Members a server assigns (IDs, `updated_at`, `merged_sources`, `source`'s
  `kind` and `client`, an exercise's `match`, a program label's `name`, `day_name` and `listed`) are
  accepted and ignored. The documents are unchanged; additive for writers.
- 2026-11-12: A workout carries its local day. `date` is the day it happened on (`started_at` in
  `timezone`), and `timezone` is the IANA zone it happened in, as Open Food Log meals have them, so
  an evening workout in Chicago isn't filed under the next day by a reader in UTC. `started_at` is
  listed in `estimates` as `/started_at` when a server worked it out (from a day alone, or the time
  of logging) rather than being given it. Both members are optional. Additive for readers. A
  validator of the earlier draft refuses them, since workouts allow no members they don't name.
- 2026-11-05: `webhook-signature-vectors.json`: worked cases for `OWS-Signature`, the HMAC-SHA256
  of `<t>.<body>` keyed with the subscription's secret. Conformance grows to the change feed and
  its tombstones, webhook subscriptions, the MCP profile's core (`ows conformance mcp`) and the
  progression vectors (`ows vectors`). The documents are unchanged.
- 2026-11-05: The MCP profile's README adds what an AI client keeps to: log only what the person
  said, ask on `needs_confirmation`, show the summary and `warnings`, respect calm mode, and send
  an `idempotency_key`. The reference server adds the extension tool `match_exercises`. The core is
  unchanged.
- 2026-11-05: The MCP tool profile splits into a core and extensions. Each tool's `_meta` names
  its profile under `dev.openworkout/profile` (`core`, or `lifterclub` for the reference server's
  own); `instructions` are the core's and name no product, with the reference server's in
  `extension_instructions`; `error_codes` becomes a list of `{code, profile, meaning}` and gains
  `unauthenticated`, `nothing_to_log`'s profile and `parse_unsure`. Breaking for readers of
  `error_codes`, which were strings.
- 2026-11-05: Two new documents. `routine.json` is a person's routine: named rows of an exercise
  ID and optional targets (sets, a rep range, load, time, distance, rest) with an optional
  `linear`/`double`/`off` rule; targets, never performed work. `log.json` is a whole log as one
  file: `exported_at`, `workouts`, and optionally `routines` and `deleted_workouts` (each with
  `deleted_at` and `merged_into`); a server may add more of the record beside them. The API core's
  export now returns a log document. Additive.
- 2026-11-05: `success: total_reps` decides short as well as done. On `linear`, a session is short
  only when the planned sets' reps add up to less than `reps`, so a set that went further makes up
  for one under its `reps_min` (5, 4, 6 reaches 15); before, any set under its `reps_min` was short.
  `increment_table` may take `success: total_reps` with `reps` too: short means under the total,
  which `on_fail` counts, and a session that reaches it adds its AMRAP band (the r/Fitness Basic
  Beginner Routine's rule). `stages` is unchanged. Vectors added.
- 2026-11-04: The Open Workout API core, `api/core.yaml`: the routes any OWS server serves
  (workouts, sets and entries, undo, the change feed, export, webhooks and exercise search),
  generated from Lifterclub's document, which stays the reference implementation with its own
  extensions. Webhook headers gain neutral names, `OWS-Signature`, `OWS-Event` and `OWS-Delivery`;
  Lifterclub also sends the `Lifterclub-` ones until v1. The TypeScript client is now
  `@openexercise/open-workout-client` (core at the root, Lifterclub's API at `/lifterclub`), and
  the Go client is package `openworkout`, a module of its own.
- 2026-11-04: Three more progression shapes in `program.json`, all additive. A `linear` rule may
  carry `stages`, with `on_fail.stage_after_drops`: the drop that makes that many at one set scheme
  also moves on to the next (StrongLifts' 5x5 → 3x5 → 3x3). A new load, `percent_of_slot`
  (`value`, `day`, optional `of`), is a percentage of another slot's current target (Texas Method's
  volume and recovery days). A `linear` increment may be a percentage (`unit: "%"`) of the load or
  training max it adds to (Madcow's 2.5% a week). 11 more vectors; a `percent_of_slot` case gives
  `reference`, the target of the slot it reads.
- 2026-11-04: Three additions to `program.json` for programs that ramp through percentages of
  training maxes (nSuns-style): a set group may carry its own `percent` of the training max on a
  `percent_training_max` slot whose load has no value, so one slot holds a lift's whole ramp; a
  `percent_training_max` load may name, in `of`, the lift whose training max it works from (a front
  squat from the back squat's), and such a slot carries no rule; and `increment_table`, or `linear`
  with success `amrap`, may name in `amrap_set` which planned set it reads, when it isn't the last
  AMRAP set. Vectors added, with `want.loads` for each group's weight. Additive.
- 2026-11-04: Missing data holds for every progression rule: a session with reps unknown on a set
  the rule reads (none missing, none logged short) is neither done nor short, so the load, stage
  and training max stay. Before, `all_sets` counted such sets as done. Vectors updated and added.
- 2026-11-04: `linear` and `increment_table` may go on a `percent_training_max` slot, where they
  move the lift's training max: replayed from the person's training max through the sessions
  logged on the slots carrying a rule, with `on_fail` taking its drop off the training max. Covers
  5/3/1-style cycles (a rule on the week's top set) and nSuns-style tables. Additive.
- 2026-11-04: `variations` progression rule in `program.json`, on a slot whose load is `choice`: a
  `ladder` of Open Exercise IDs, easiest first, including the slot's own. The step to do is the
  last one logged, or the next when every planned set reached `reps` (or `hold_s` on timed sets).
  Any step counts as the slot. For bodyweight progressions; additive.
- 2026-11-04: `stages` progression rule in `program.json`: the slot's sets and then each scheme in
  `stages`. A short session moves to the next stage at the same load, every set done adds
  `increment`, and a short session on the last stage starts again from `restart` (`from` the last
  load or the last first-stage success, less `drop_percent`, plus `add`). `success` may be
  `total_reps`, where a set that went further makes up for a short one. The rule text now also
  says which sessions count for a slot: those logged on a day whose slot for the exercise has the
  same load and rule, so one lift can progress separately as a heavy and a light slot. Additive.
- 2026-11-04: Progression rules in `program.json`. A slot's `load` now says only where the load
  comes from; the new load type `last` replaces `last_plus`. A slot may carry a `progression` rule
  saying how the load moves: `linear` (an `increment` on success, with success as `all_sets`,
  `total_reps` or `amrap`), `double` (a rep range, then an increment) or `increment_table` (the
  AMRAP set's reps pick an increment from `bands`), each with an optional `on_fail` (`after_misses`,
  `drop_percent`, moved from the load). Breaking: `last_plus` with `value` and `unit` is now `last`
  with `progression: {type: linear, increment: {value, unit}}`. Readers should treat an old
  document the same way. Research and the rules still to come are in Lifterclub's
  `docs/progressions.md`.
- 2026-11-03: `calories` and `heart_rate_bpm` added to a set: kilocalories as a machine or app
  reported them, and the average heart rate over the set. Both optional, named after the Open
  Exercise metrics `calories` and `heart-rate`, for cardio logged by other apps and watches.
- 2026-11-02: `updated_at` added to a workout: when the stored record last changed, by the server's
  clock, any change to the workout, its entries, sets or program label. Optional; for mirroring a
  log through a change feed.
- 2026-11-01: Published alongside the OWS MCP tool profile (`mcp/tools.json`). Exercises are
  identified by Open Exercise IDs (`https://openexercise.org/schema/v0/exercise.json`). No schema
  change.
- 2026-10-30: `program.json` added: a program as a library publishes it. A workout may carry a
  `program` label naming the program day it was part of; `listed: false` means the program was
  withdrawn and says nothing more.
- 2026-10-29: `merged_sources` added to a workout: other records of the same session merged into
  it, such as the same run imported from two apps.
- 2026-10-29: `v0` introduced: a workout with its `source`, exercise entries with their `exercise`
  match (`catalogue`, `close`, `custom` or `unmatched`) and the user's own `text`, sets, and every
  inferred value listed in `estimates` by JSON pointer.
