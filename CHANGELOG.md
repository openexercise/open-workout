# Changelog

The running record of this repository: the Open Workout Schema, the MCP tool profile and its template
server, the API core, the conformance suite, and the Go and TypeScript clients. Until v1 the
schema, profile, API documents and clients are published here from Lifterclub, the reference
implementation (`scripts/publish-openworkout.sh` there).

Versions follow semantic versioning and are released per client, as git tags: `clients-ts-vX.Y.Z`
(version file `clients/ts/package.json`; the tag publishes to npm) and `clients/go/vX.Y.Z` (the Go
module in `clients/go`). The schema itself is the v0 draft; its own changes are in
[`schema/CHANGELOG.md`](schema/CHANGELOG.md). `git log` has the detail.

## Still to do

Known gaps and deferred work, removed when it ships (and recorded under Unreleased).

- **v1:** freezes when the first application outside Lifterclub writes the schema in production;
  after that changes are additive, through RFCs ([README.md](README.md),
  [`schema/CHANGELOG.md`](schema/CHANGELOG.md)).

## Unreleased

- **Changed:** a routine row's `progression` (`schema/v0/routine.json`) takes more of a program slot's rule:
  `increment_table` with `bands`, which reads the row's last set for as many reps as possible, and `success:
  total_reps` with `reps` on `linear`. A rule counts a session only when every planned set reached its reps at the
  session's heaviest weight (SPEC section 5). `api/v1.yaml` adds the same to `RoutineRule` and `sets` to a routine
  target; the TypeScript client's core and `/lifterclub` types follow. Additive for documents.
- **Changed:** the MCP profile's goal tools (the reference server's own, not core) take a steps goal: `metric` `steps`
  with no `exercise_id`, counted from a phone's health store. `api/v1.yaml` adds `PUT` and `DELETE /v1/steps`, `steps`
  in the export and `steps_consent` on `/v1/me`; the TypeScript client's `/lifterclub` types follow. No core tool changed.
- **Changed:** the MCP profile's `update_profile` (the reference server's own tool, not core) takes `diets`, the
  diets a person says they follow, and `get_profile` describes them. No core tool changed.
- **Changed:** the Open Food Log copies follow OFL v0.6 (`schema/ofl/v0`, `api/ofl-core.yaml` and the TypeScript
  client's `/openfoodlog` types): more `diet_flags`, diets on recipes, saved meals and meals, and a `diet` filter
  on food search and the recipe and saved-meal lists. `api/v1.yaml` carries the same and the profile's `diets`.
- **Changed (breaking for routines): OWS 0.3** (`schema/`, published from Lifterclub; `schema/CHANGELOG.md`
  has the detail). A routine row names its exercise `exercise: {id, name}`, its weight as a `load` object and
  its rest `rest_s` (a program slot too), and a routine's program is `from_program`; readers keep the old
  names until v1. A load may say `assist`, and `source.kind` gains `a2a` and `device`, shared with Open Food
  Log 0.5. The examples and the developer guide use the new names.
- **Changed:** `api/v1.yaml` refers to the Open Food Log schemas, copied in under `schema/ofl/v0/`, instead of
  restating them, and `api/ofl-core.yaml` carries the published schemas; both cores drop `format: uuid` on
  opaque IDs. The TypeScript client copies the OFL schemas in before generating its types
  (`scripts/ofl-bundle.mjs`) and takes `js-yaml` as a dev dependency.

- **Changed:** Dependabot no longer offers `@types/node` majors. The types track the oldest Node
  each package supports (`clients/ts` >=20, `partner-app` >=22), not the newest release.

- **Changed:** The Pages deploy uses `actions/upload-pages-artifact` v4.0.0 (was v3.0.1). v3 calls
  `actions/upload-artifact@v4` by tag inside itself, which the organization's SHA-pinning policy can
  refuse; v4 pins it by SHA. The site is unchanged: v4 leaves dotfiles out, and the site has none.

- **Changed:** `main` is protected (pull request, squash only, linear history, no force push or
  deletion), and release tags can't be moved or deleted. CI's `required` job is the one check a pull
  request needs: it covers the existing jobs plus a PR title check and gitleaks on the pull
  request's commits. Every action is pinned to a SHA on `ubuntu-24.04`, workflows get read-only
  permissions and timeouts, the Pages deploy now reports its URL (its step had no `id`), and the
  repository gains Dependabot, CODEOWNERS and a PR template.

## clients-ts-v0.8.0 — 2026-11-22

The TypeScript client carries Open Food Log v0.4's nutrients in its `/openfoodlog` entry and
Lifterclub's body weights and Live Activity push in its `/lifterclub` entry. Additive since 0.7.0; the
Open Workout core is unchanged, and the Go client stays at v0.3.0.

- **Open Food Log core v0.4** (`api/ofl-core.yaml`, published from Lifterclub): 33 more nutrient keys,
  85 in all: the 18 amino acids, six single sugars, `la_g`, `dpa_g`, retinol and five carotenoids, and
  `fluoride_ug`. The client's OFL types follow.
- **Lifterclub's body weight and Live Activity in the reference API and tool profile** (published from
  Lifterclub): `api/v1.yaml` gains `/v1/body-weights` (opt-in, Lifterclub's own, in no core),
  `tracks_weight` and `weight_consent` on `/v1/me` and the profile, and `PUT /v1/live-activity`;
  `mcp/tools.json` gains the Lifterclub-profile tools `log_body_weight` and `get_body_weights`, and
  `update_profile` takes `tracks_weight`. The Lifterclub types in the TypeScript client follow; the
  Open Workout core and its tools are unchanged.

## clients/go/v0.3.0 and clients-ts-v0.7.0 — 2026-11-18

Both clients carry Open Workout 0.2: a workout's `routine`, `paused_s` and `totals`, and a set's
`steps` and `completed_at`, read and written. Go v0.3.0 only adds fields (`WorkoutRoutine`,
`SessionTotals`); TypeScript 0.7.0 adds them to the core and Lifterclub types. Additive.

- **Conformance:** the `document` check posts an OWS 0.2 document with `ended_at` and the 0.2
  members. A server must accept it and keep `ended_at`; keeping the 0.2 members is its choice. A
  server that refused `ended_at` (Lifterclub did, until this release) now fails it. The template
  server keeps `paused_s`, `totals`, and a set's `steps` and `completed_at`.
- **API core:** the workout write documents `ended_at`, and the 0.2 members' descriptions say what a
  server does with them. Published from Lifterclub, which now stores all five.
- **Schema 0.2** (#30 to #34, proposed in #35): a workout's `routine`, `paused_s` and `totals`, and
  a set's `steps` and `completed_at`, in `workout.json`, SPEC.md, the developer guide, the API
  core's workout write (which accepts all five), the Go and TypeScript clients, and a new example,
  `examples/watch-session.json`. Published from Lifterclub, the reference server. Additive.
- **`x-melon-` registered** in the README's extension vendors.
- **Extension vendors are registered:** the README gains the "Extension vendors" table SPEC.md
  section 8 points to, with `x-lifterclub-`; GOVERNANCE.md no longer links Lifterclub's private
  repository and says where `schema/CHANGELOG.md` is written.
- **The developer guide on the site:** openworkout.dev serves `docs/developer-guide.md` at
  `/guide/`, linked from the navigation, the home page and the quickstarts. Every Markdown page's
  relative links now go to the site's own page or file where there is one (the spec, quickstarts,
  changelog, MCP profile, schemas, examples), else to GitHub, and headings carry GitHub's IDs, so
  `#anchors` work in both places (the quickstarts' `#where-to-run-them` didn't before). A test
  builds the site and fails on any link that leads nowhere.
- **TypeScript client 0.6.0** (`clients-ts-v0.6.0`): the OFL core's recipes, saved meals and copying
  a meal, `barcode_unavailable`, and the export's own exercises and phrases in the Lifterclub types.
  Additive since 0.5.0.
- **`ows validate` knows every document and needs no checkout:** it validates logs and routines as
  well as workouts and programs, and uses the schemas built into the command, so an installed
  `ows` works anywhere. `examples/` gains a routine and a log.
- **Conformance: `document`:** a new check posts an OWS workout document as another app exports it
  and checks the server keeps its time zone, local day, loads and set types, reads
  `source.external_id`, and ignores what it assigns and every `x-` member, as the API core says.
  A server that refused documents passed before; it fails now.
- **The template server takes OWS documents:** `POST /v1/workouts` accepts `$schema`,
  `ows_version`, `timezone`, `estimates` (as pointers into the body), `ended_at`, loads as
  `{value, unit}`, set types, an entry's `exercise` and `text`, `source.external_id` and `x-`
  members at any level, so the Go client's `LogDocument` works against it. Workouts now carry
  `date` and `timezone`, and a start worked out from a day is listed as `/started_at` in
  `estimates`. Candidates to confirm, and search results, carry `measurement_type`, `is_custom`
  and `score`, as the API core requires.
- **MCP profile:** `log_workout`'s `exercise_id` example names the catalogue's
  `oec:barbell-bench-press` (it said the renamed `oec:bench-press`). Conformance compares input
  schemas with descriptions, so a server checked against this profile needs the new wording.
- **API reference (`api/v1.yaml`) and the TypeScript client's Lifterclub types:** the export holds
  the person's own `exercises`, `exercise_phrases` and `food_phrases`.
- **Contributor and developer guides:** `CONTRIBUTING.md` now covers setup, which paths are
  published from Lifterclub until v1, how a schema change is proposed here and lands there, adding
  conformance checks, the checks to run and releases; `docs/developer-guide.md` walks through the
  documents member by member, the API core, webhooks, the MCP profile, conformance and the clients.
  `examples/lower-day.json` shows a local day, set types, an unmatched entry, cardio and an estimate.
- **Schema 0.1:** versions, extension members and a prose specification (`schema/v0/SPEC.md`).
  Workouts, routines, programs and logs gain `ows_version`; workouts, entries, sets, routines, rows,
  programs, days and slots allow `x-<vendor>-…` members. The Go client's `Workout` reads
  `ows_version`. Additive ([`schema/CHANGELOG.md`](schema/CHANGELOG.md)).
- **The specification on the site:** openworkout.dev serves `SPEC.md` at `/schema/v0/spec/`, linked
  from the schema page, and Markdown tables now render.
- **Lifterclub's API changes, published:** the API core's `WorkoutInput` names `ows_version`, and
  `api/v1.yaml`, `api/ofl-core.yaml` and the TypeScript client's types catch up with recipes, saved
  meals, targets, meal photos and the import sources (no client release yet).

## clients/go/v0.2.0 and clients-ts-v0.5.0 — 2026-11-13

Both clients catch up with the schema and the API core: the workout's local day and time zone,
OWS documents written as they are, and Open Food Log in the TypeScript client. Go v0.2.0 only adds
fields and `LogDocument`; TypeScript 0.5.0 breaks core-only clients (#18).

### Added

- **Lifterclub's changes since 2026-11-05, published** (#18): TypeScript client 0.5.0 (on npm)
  with an `/openfoodlog` entry; the API cores take OWS documents as they are; the Go client's
  `SetInput.Type`, `WorkoutInput.Estimates` and `LogDocument`. **Breaking** for core-only clients
  (mightydotrun/lifterclub#140): writes, deletes and lists lose Lifterclub's own fields (`summary`,
  `new_records`, `warnings`, `totals` and others), and `Problem` loses three codes.
- `routine.json` (a person's routine: exercise rows with optional targets and a rule) and
  `log.json` (a whole log as one file); the API core's export returns a log document (#12).
- `mcp/template`: a Go MCP server for the core profile with an in-memory store, its own module (#13).
  It now also serves the API core at `/v1` (workouts, undo, change feed with tombstones, export,
  search, signed webhooks) and passes `ows conformance`, with an example partner app and quickstarts
  (#16).
- The MCP README's "What an AI client keeps to", and the reference server's extension tool
  `match_exercises` (#14).
- Conformance: `change-feed`, `tombstone` and `webhooks` REST checks, `ows conformance mcp`,
  `ows vectors` for the progression vectors, and `webhook-signature-vectors.json` with
  `conformance.Sign`/`VerifySignature` (#15).
- A workout's local `date` and IANA `timezone`; the Go client reads both and sends `timezone` (#17).

### Changed

- **Breaking:** the MCP profile splits into a core and extensions (`dev.openworkout/profile` in each
  tool's `_meta`), and `error_codes` becomes a list of `{code, profile, meaning}` (#13).
- `success: total_reps` decides short as well as done on `linear` and `increment_table` (#12).

## clients/go/v0.1.0 — 2026-11-04

The Open Workout API core and neutral clients (#11). The TypeScript client became
`@openexercise/open-workout-client` 0.4.0, published to npm by hand on 2026-11-05 (a new package
name), so it has no tag.

- **Added:** `api/core.yaml`, the routes any Open Workout server serves (workouts, sets and entries,
  undo, change feed, export, webhooks, exercise search); `api/v1.yaml` is Lifterclub's whole API.
- **Added:** the Go client as package `openworkout`, a module of its own.
- **Changed:** webhooks are signed in `OWS-Signature`, with `OWS-Event` and `OWS-Delivery`.
- **Changed:** the TypeScript client serves the core at its root and Lifterclub's API at
  `/lifterclub`.

## clients-ts-v0.3.0 — 2026-11-04

- **Added:** StrongLifts, Texas Method and Madcow progressions in `program.json`: `stages` on a
  `linear` rule, the `percent_of_slot` load and percentage increments, with 11 more vectors (#10).
- **Added:** program targets carry `start_key` in `api/v1.yaml` (#10).

## clients-ts-v0.2.0 — 2026-11-04

- **Added:** progression rules in `program.json` (`linear`, `double`, `increment_table`, `stages`,
  `variations`), training-max progressions and `progression-vectors.json` (#8).
- **Changed (breaking for v0 documents):** the `last_plus` load is now `last` with a `linear` rule
  (#8).
- **Changed:** per-app limits of 1,200 reads and 120 writes a minute (#7).
- **Added:** GOVERNANCE.md, CODE_OF_CONDUCT.md and SECURITY.md (#7).
- **Fixed:** the site serves the progression vectors as a file, not a schema (#9).

## clients-ts-v0.1.1 — 2026-11-04

The first tagged release, and everything before it.

- **Added:** Open Workout Schema v0 (workout, program), the MCP tool profile, `ows validate`,
  examples and the openworkout.dev site (2026-11-01).
- **Added:** a workout's `updated_at` (2026-11-02), and a set's `calories` and `heart_rate_bpm`
  (#1).
- **Added:** `ows conformance <base-url>` and the `conformance` package, checking a server's REST API
  (#3).
- **Added:** `api/v1.yaml` and the Go and TypeScript clients (#4); the TypeScript client released to
  npm as `@openexercise/lifterclub-client` from a `clients-ts-v*` tag, with trusted publishing (#5,
  #6).
