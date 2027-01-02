# Changelog: standard-blog

All notable changes to the standard example line, go-rest-boilerplate built into a blog service, newest first.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/): each release groups its changes
under Added, Changed, Removed and Fixed, in that order.

Each release is an annotated git tag `standard-blog/vX.Y.Z` on `examples/standard-blog`: its minor follows the
`master` release the line is built on, and its patch counts the line's own releases. Merging a release's pull
request into the line tags its merge commit, and the release workflow publishes the release's section below as
the GitHub Release notes. The changes of `master` are in [CHANGELOG.md](CHANGELOG.md);
[RELEASING.md](RELEASING.md#example-lines) describes the flow.

## Unreleased

Changes on `examples/standard-blog` that are not in a release yet.

## [standard-blog/v0.8.0] - 2027-01-03

The fifth release of the standard example builds it on master v0.8.0 and gives it its first scheduled job: sessions
that expired more than 7 days ago are removed every hour, by one replica, so the table `sessions` no longer grows
without end. An upgrade runs two migrations and has nothing to change.

### Added

- **Old sessions are removed**: every refresh stores a session, and nothing removed them, so the table `sessions`
  only grew. The job `identity.session-cleanup` now deletes each session 7 days after it expired, every hour, on the
  one replica that holds the job's lease. The setting `LEASE_TTL`, 30 seconds by default, says how long a replica
  that crashed keeps the job. An upgrade runs two migrations: the table `leases`, and an index on
  `sessions.expires_at`, whose creation blocks writes to `sessions` until it is built.
  ([492d660](https://github.com/snykk/go-rest-boilerplate/commit/492d660fe13833e579ec3275ce2dfcacd33ada03),
  [ea8f746](https://github.com/snykk/go-rest-boilerplate/commit/ea8f746969ab06f61e1608e3d5ff850d84b1ec89))

### Changed

- **Built on master v0.8.0**: the line merges master's v0.7.0 and v0.8.0, whose changes
  [CHANGELOG.md](CHANGELOG.md) lists: headers an API adds to the CORS policy, and the packages for scheduled jobs,
  leases and calls to external APIs.
  ([5deeeaa](https://github.com/snykk/go-rest-boilerplate/commit/5deeeaa85fd91be1c547b162968d2eed907ed0c3))

### Fixed

- **A refresh whose session has just been removed answers 401**: it ended in a 500 when the session was deleted
  while the refresh waited for another change of the same user. It is now refused as `invalid_token`, like any
  unknown token.
  ([ac7fe1f](https://github.com/snykk/go-rest-boilerplate/commit/ac7fe1ffd1808a44f8f97dbbc500d9e46accd4c0),
  [ea8f746](https://github.com/snykk/go-rest-boilerplate/commit/ea8f746969ab06f61e1608e3d5ff850d84b1ec89))
- **The extension guide says what holds on this line too**: `docs/extending.md` said that no module has a scheduled
  job or sends mail yet, and that `NewHandler` builds the modules, which is true of the core and not of this line.
  It now says so of the core.
  ([28b377d](https://github.com/snykk/go-rest-boilerplate/commit/28b377d42d0a4e4326d29894955bc3a7a66e0dcd))

## [standard-blog/v0.6.1] - 2026-12-29

The fourth release of the standard example builds it on master v0.6.1, which closes a vulnerability in
`golang.org/x/net` and brings the weekly security scan to the line, and rewrites the README commands that an
interactive zsh could not run.

### Changed

- **Built on master v0.6.1**: the line merges master's v0.6.1, whose changes [CHANGELOG.md](CHANGELOG.md) lists. It
  closes [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052) in `golang.org/x/net`, brings the weekly security scan to
  this line, and names a nested field of a refused body by its path.
  ([9244c6e](https://github.com/snykk/go-rest-boilerplate/commit/9244c6ee2fe742ca227e62df73b64b56c4f69949))

### Fixed

- **README commands that run in zsh**: the commands of the example's sections carry no comment behind them, which an
  interactive zsh takes as arguments: `make docker-up` ended in an error, and `curl` asked for more addresses.
  ([0bc990f](https://github.com/snykk/go-rest-boilerplate/commit/0bc990ff9876b369c7f2e22003248233ebcac909))

## [standard-blog/v0.6.0] - 2026-12-08

The third release of the standard example builds it on master v0.6.0 and takes up its error origins: the
identity module runs its six transactions through `database.InTransaction`, so a failed begin or commit shows
where it happened, and the bus logs a failure of the comment module's `ArticleDeleted` handler with its stack
and the deleting request's `request_id`, which the line's tests now check.

### Changed

- **Built on master v0.6.0**: the line merges master's v0.6.0; [CHANGELOG.md](CHANGELOG.md) lists master's
  changes. A failure of the comment module's `ArticleDeleted` handler is logged by the bus as
  `event handler failed` with its `error_stack`, from the comment gateway that met it through the handler, and
  with the deleting request's `request_id`; the comment card and the README's learning path say so.
  ([f50cba4](https://github.com/snykk/go-rest-boilerplate/commit/f50cba49fef95bd22fe910a6bc7f7a826985f7a3),
  [be5fb92](https://github.com/snykk/go-rest-boilerplate/commit/be5fb92583b4b9f749769d44413c520ba547ee90))

### Fixed

- **`identity`'s transactions show where they failed**: the identity gateway's six transactions, over
  secrets, sessions, the unit of work and a user's update, run in `database.InTransaction`, so a failed
  begin or commit reaches the request's record with its `error_stack`; the errors they return themselves
  come back as before.
  ([c251c13](https://github.com/snykk/go-rest-boilerplate/commit/c251c13ee265b391a2633e6d8cf1b386fe04a8ba))

## [standard-blog/v0.5.0] - 2026-12-05

The second release of the standard example builds it on master v0.5.0: the access record v0.5.0 writes for
each request now covers the line's identity and comment endpoints, those modules record a request's
unexpected error in it with the stack from the gateway that met it, and the identity module keeps the
verification code out of it; the tests that read the logs check that no password, code or token reaches a
record. It also tests the sign-in race on Postgres and fixes the example's README, help and map.

### Added

- **The verification code stays out of the logs**: the identity module names `code` among the keys of its
  request bodies that hold a secret, and the application redacts them in the access record besides the keys
  of `LOG_REDACT_KEYS`.
  ([390f17c](https://github.com/snykk/go-rest-boilerplate/commit/390f17c83596761a92ef95111a5c581cf0a5f7b0))
- **A test of the sign-in race on Postgres**: a sign-in and a password reset run against each other in both
  orders on real tables; the sign-in's session ends revoked, or the sign-in is refused.
  ([4d68d9d](https://github.com/snykk/go-rest-boilerplate/commit/4d68d9d930d17f450b7781ee947e64b5f9587d60))

### Changed

- **Built on master v0.5.0**: the line merges master's v0.4.2 and v0.5.0, so each request's access record
  carries its redacted query and JSON body, its caller and the origin of an unexpected error;
  [CHANGELOG.md](CHANGELOG.md) lists master's changes. The tests that read the logs check that no password or
  token reaches a record, and accept a customer's email in an access record.
  ([10bd3bd](https://github.com/snykk/go-rest-boilerplate/commit/10bd3bdba25abb2db183a94d42787108443ae9b0),
  [937b0ff](https://github.com/snykk/go-rest-boilerplate/commit/937b0ff8194292c1ee80ebb9b7e2249054eb7ad5))
- **`identity` and `comment` record an unexpected error in the request's record**: their gateways wrap a
  store error with `errstack` where they first meet it, and their handlers record it with
  `httpserver.RecordError`, so the access record holds `error` and an `error_stack` from the gateway up
  through the use case; the `identity request failed` and `comment request failed` records are gone. A comment
  failure while an article is deleted is still logged by the event bus, as `event handler failed`, without a
  stack.
  ([19da4a2](https://github.com/snykk/go-rest-boilerplate/commit/19da4a24f77e221ae04697cb721b9bf20c47455a),
  [4b3672b](https://github.com/snykk/go-rest-boilerplate/commit/4b3672b6b9e0966aeccb96eaa08c85da82386759))

### Fixed

- **The example's README, help and map**: the roles bullet says only the article module's endpoint
  annotations change, the learning path compares with `origin/master` and lists this release's steps, the
  Mail bullet points at the identity module's mail gateway, `make help` names Mailpit for `docker-up`, and
  AGENTS.md's map names CI's `smoke` job.
  ([5ac46b1](https://github.com/snykk/go-rest-boilerplate/commit/5ac46b1b905a558b0782c41d2cb40f22d91ac625))

## [standard-blog/v0.4.0] - 2026-11-28

The first release of the standard example grows the core into a blog with users: an identity module with JWT
sign-in, email verification, rotating refresh tokens, password resets and roles; a comment module that reaches
articles and authors only through their module APIs and removes a deleted article's comments on an in-process
event; development seed data; and a compose stack with Mailpit, all on master v0.4.1.

### Added

- **The identity module**: users register with an email and a password, verify the email with a mailed code,
  and sign in for short-lived JWT access tokens and refresh tokens that rotate at each use; a refresh token
  used again after its grace revokes its whole sign-in. A forgotten password is reset with a mailed token, a
  signed-in user changes it by giving the current one, and both revoke every session. Everyone who registers
  is a `reader`, and article changes and drafts need the role `editor`; failed sign-ins in a row lock the
  account for a while; and the mail goes out through the platform's mail queue, to Mailpit in the compose
  stack for local development.
  ([0e82707](https://github.com/snykk/go-rest-boilerplate/commit/0e827075031ffde28f3d1587aaa05c3652ebe505),
  [d983c19](https://github.com/snykk/go-rest-boilerplate/commit/d983c19ce123b4b90405aaf9fe8438528b1c92f0),
  [60abb12](https://github.com/snykk/go-rest-boilerplate/commit/60abb121f6a1ec4864a2f73c61c9d28e943e5eb4),
  [e9e5194](https://github.com/snykk/go-rest-boilerplate/commit/e9e5194ce28c0e8fbce61af2e07336e5433e990f))
- **The comment module**: a signed-in user comments on a published article, anyone lists an article's comments
  newest first, all of them or one author's, and the comment's author or an editor deletes it. The module asks
  whether an article is published and for the author's display name only through the article and identity
  modules' APIs and keeps that name with the comment; when the article module announces `ArticleDeleted`, the
  article's comments are removed with it.
  ([31585f3](https://github.com/snykk/go-rest-boilerplate/commit/31585f3fe3ae468b2ab10db26ac8248e2e92a3c9),
  [d8ea324](https://github.com/snykk/go-rest-boilerplate/commit/d8ea3245d0e51eda238efa5fe74369404d3d8732))
- **Seed data**: `make seed`, or the compose stack's `seed` profile, fills a development database with two
  verified accounts, an editor and a reader, two published articles and a draft, and two comments by the
  reader, created through the API with its rules. It skips what already exists, so it is safe to run twice,
  and finishes what an interrupted run left; it refuses `APP_ENV=production`, and the production image does
  not contain it.
  ([34aa80e](https://github.com/snykk/go-rest-boilerplate/commit/34aa80ed8be35b0bc4162b7abe7470980f4c04ab))
- **The example's documentation and a smoke test**: the README's example section says what the line adds to
  `master`, how to run it with its seed data, which flows to try with curl, which commits to read in order,
  and the API section shows how an operator grants the editor role in production; the OpenAPI document and
  the article card show that article changes and drafts need an editor's access token. CI builds the seed
  image too, and a smoke test starts the compose stack, seeds it, signs in, comments, and finds a
  verification email in Mailpit.
  ([a86e909](https://github.com/snykk/go-rest-boilerplate/commit/a86e9090ff8802613880ee4b61c6f58499d3c672))

[standard-blog/v0.8.0]: https://github.com/snykk/go-rest-boilerplate/compare/standard-blog/v0.6.1...standard-blog/v0.8.0
[standard-blog/v0.6.1]: https://github.com/snykk/go-rest-boilerplate/compare/standard-blog/v0.6.0...standard-blog/v0.6.1
[standard-blog/v0.6.0]: https://github.com/snykk/go-rest-boilerplate/compare/standard-blog/v0.5.0...standard-blog/v0.6.0
[standard-blog/v0.5.0]: https://github.com/snykk/go-rest-boilerplate/compare/standard-blog/v0.4.0...standard-blog/v0.5.0
[standard-blog/v0.4.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.4.1...standard-blog/v0.4.0
