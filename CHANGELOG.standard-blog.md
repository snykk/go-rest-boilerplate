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

### Added

- **The identity module**: users register with an email and a password, verify the email with a mailed code,
  and sign in for short-lived JWT access tokens and refresh tokens that rotate at each use; a refresh token
  used again after its grace revokes its whole sign-in. A forgotten password is reset with a mailed token, a
  signed-in user changes it by giving the current one, and both revoke every session. Every user has the role
  `reader`, and article changes and drafts need the role `editor`; failed sign-ins in a row lock the account
  for a while; and the mail goes out through the platform's mail queue, to Mailpit in the compose stack for
  local development.
- **The comment module**: a signed-in user comments on a published article, anyone lists an article's comments
  newest first, all of them or one author's, and the comment's author or an editor deletes it. The module asks
  whether an article is published and for the author's display name only through the article and identity
  modules' APIs and keeps that name with the comment; when the article module announces `ArticleDeleted`, the
  article's comments are removed with it.
- **Seed data**: `make seed`, or the compose stack's `seed` profile, fills a development database with two
  verified accounts, an editor and a reader, two published articles and a draft, and two comments by the
  reader, created through the API with its rules. It skips what already exists, so it is safe to run twice,
  and finishes what an interrupted run left; it refuses `APP_ENV=production`, and the production image does
  not contain it.
- **The example's documentation and a smoke test**: the README's example section says what the line adds to
  `master`, how to run it with its seed data, which flows to try with curl, which commits to read in order,
  and how an operator grants the editor role in production; the OpenAPI document and the article card show
  that article changes and drafts need an editor's access token. CI builds the seed image too, and a smoke
  test starts the compose stack, seeds it, signs in, comments, and finds a verification email in Mailpit.
