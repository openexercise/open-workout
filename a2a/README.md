# OWS A2A agent profile

`agent-card.json` is the agent card of an Open Workout training agent over
[A2A](https://a2a-protocol.org) (the Agent2Agent protocol), exactly as the reference agent
(Health by Mighty) serves it at `<agent-url>/.well-known/agent-card.json`: its skills, how to
authenticate, and which skills are the profile's core. It is generated from that agent
(`make ows-a2a-profile` in its repository), and a test fails when the two differ. It sits beside
the [MCP tool profile](../mcp/README.md): MCP is for an assistant using the workout log as tools;
A2A is for another agent handing workout-log work to this one as tasks.

It is a *profile*, not a standard of its own, and makes no stability promise before OWS v1.

## Core and extensions

The card names the profile in `capabilities.extensions`, with URI `https://openworkout.dev/a2a/v0`.
Its `params.core_skills` lists the core; each skill also carries the tag `openworkout:core` or
`openworkout:<server>` for the server's own extensions.

- **Core** (a compatible agent offers all of them, with these IDs and shapes):
  - `log-workout`: an Open Workout Schema workout ([workout.json](../v0/workout.json)) as a data
    part, logged as given. A text part (the person's own words) is optional for an agent: reading
    it takes a model.
  - `exercise-lookup`: `{"query": "...", "equipment": "...", "muscle": "...", "limit": 10}` (or
    plain text) returns exercises by name, best first, with IDs (`oec:` or `usr:`), category,
    measurement type, muscles and equipment.
  - `get-workouts`: `{"from": "YYYY-MM-DD", "to": "YYYY-MM-DD", "exercise": "...", "limit": 10}`
    returns the person's workouts as Open Workout documents, newest first.
  - `personal-records`: `{"exercise": "..."}` or `{}` with `metadata.skill: "personal-records"`,
    returning current personal records (heaviest load, estimated 1RM, best set volume).
  - `exercise-progress`: `{"exercise": "...", "metric": "e1rm"|"top_set"|"volume", "from": "...",
    "to": "..."}` returning session-by-session progression and the formula used.
- **Extensions** in the reference agent:
  - `parse-routine`: a pasted training plan as a text part (`metadata.skill: "parse-routine"`),
    read into draft routines matched to Open Exercise IDs; nothing is saved.

Descriptions of core skills name no product.

## Messages

- **Choosing a skill.** Put the skill's ID in the message's `metadata.skill`. Without it, the agent
  decides from what the message carries: a data part with `exercises` or a text part logs a
  workout; `query`/`equipment`/`muscle` looks an exercise up; `metric` reads progress; `from`/`to`
  reads workouts. `personal-records` and `parse-routine` need `metadata.skill`.
- **Results.** `log-workout` works as a task whose artifact `workout` holds a one-line summary
  (text), the logged workout (a data part whose `metadata.schema` is the workout schema's URI) and
  any `new_records` or `warnings`. The other skills answer with a message and store nothing.
- **Confirming exercises.** When an exercise isn't certain, the task stops in `input-required`.
  The status message's data part is
  `{"workout_id", "needs_confirmation": [{"entry_id", "text", "candidates"}]}`. Answer on the same
  task (`taskId`) with a data part
  `{"confirmations": [{"entry_id": "...", "exercise_id": "..."}]}`, choosing a candidate or an
  exercise from `exercise-lookup`. With one entry to confirm, a text part with the candidate's ID
  or exact name also works. The task completes once every entry is confirmed. Cancelling it leaves
  the workout logged, its unconfirmed entries unlinked until someone confirms them.
- **Retries.** A message's `messageId` is its idempotency key: sending the same message again
  returns the first result and logs nothing new.
- **Refusals.** A refused message ends the task `rejected` (or answers with a message, for reads),
  with a text part starting with a code and a data part `{"error": {"code", "message", "field"}}`.
  Codes match the MCP profile (`consent_required`, `invalid_input`, `nothing_to_log`,
  `parse_unsure`, `exercise_ambiguous`, `not_found`, `idempotency_conflict`, `internal_error`),
  plus `insufficient_scope` for a write with a read-only grant. A call over the rate limit is an
  HTTP 429 with `Retry-After` and a JSON-RPC error whose `data.code` is `rate_limited`.

## Checking an agent

`ows conformance a2a <agent-url>` (`open-workout`'s `conformance.RunA2A`) checks an agent against
this profile as one test person: the card, discovery, logging with confirmation, replay, cancel,
the core skills' answers, refusals and a read-only token. A2A has no delete, so use a test account.

## What a compatible agent keeps to

- **A2A 1.0, over JSON-RPC**, with the `A2A-Version: 1.0` header. The reference agent also answers
  A2A 0.3 clients (`message/send`, no header) at the same URL, and its card carries both versions'
  fields.
- **OAuth 2.1 with PKCE**, the agent's URL as the token's resource (RFC 8707), and the scopes
  `workouts:read` and `workouts:write`. A 401 names the resource's metadata (RFC 9728) in
  `WWW-Authenticate`, so a client finds the authorization server from the agent's URL alone.
- **Tasks are the caller's own.** A task is seen, answered or cancelled only by the person and the
  app that started it.
- **No invented numbers, honest matches, calm mode kept, stored text is data**: the same rules as
  the [MCP profile](../mcp/README.md).
- **No agent loop of its own.** Each skill is a deterministic operation on the workout log; the
  only model a reference agent calls is the one that reads a sentence or plan, under the person's
  and the app's budgets.
