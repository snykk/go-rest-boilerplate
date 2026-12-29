# Releasing go-rest-boilerplate

Every change reaches `master` through a release branch and a pull request that the owner of the repository
reviews and merges on GitHub. Nothing is pushed to `master` directly, and a published tag is never moved: a
release that needs a fix is followed by the next version.

## Versions

Versions follow [Semantic Versioning](https://semver.org/) with a `v` prefix, and the version is the tag:
there is no version file. Binaries get it at build time (`VERSION` in `deployment/Dockerfile`), which
`internal/platform/buildinfo` reports. Before v1.0.0:

- a minor version (`v0.4.0`) adds capabilities, or changes the layout or the rules that a project built on
  the boilerplate follows;
- a patch version (`v0.3.1`) only fixes.

A change to the repository's tooling, such as CI or the release workflow, is a patch.

## Branches

- A change is made on a topic branch named after its commit type and what it does, such as
  `feat/platform-mailer`, `fix/client-ip-behind-proxies` or `docs/releasing`. Types: `feat`, `fix`,
  `refactor`, `test`, `docs`, `chore`, `ci`.
- A topic branch starts from `origin/master`, or from `origin/examples/<line>` when it targets an example line
  (see Example lines). Never start a branch at another branch's tip.
- A branch that needs another branch that is not released yet takes it with a merge commit,
  `git merge --no-ff <dependency>` ("Merge branch 'feat/x' into feat/y"). Merge only direct dependencies.
- Commit messages follow AGENTS.md: `<type>(<scope>): <title>` and a body of one paragraph.
- A topic branch records what it changes in CHANGELOG.md, under `## Unreleased`: one entry per change for
  someone using the boilerplate, under Added, Changed, Removed or Fixed, without commit links, which a topic
  branch cannot know for sure until it is merged. When two topics add entries under the same heading, the
  merge into the release branch keeps both.

## A release, step by step

1. Create the release branch from `origin/master` and merge every finished topic branch into it with
   `--no-ff`, dependencies first. Git's default message, such as "Merge branch 'feat/x' into release/vX.Y.Z",
   is the right one:

   ```sh
   git fetch origin
   git switch -c release/vX.Y.Z origin/master
   git merge --no-ff feat/x
   ```

2. Close the release branch with these commits, in this order:
   - the README, when the release changes what it describes, and always its Versions table;
   - `docs: record vX.Y.Z in the changelog`. It adds a section `## [vX.Y.Z] - YYYY-MM-DD` under
     `## Unreleased` in CHANGELOG.md and moves into it the entries the topic branches wrote under Unreleased,
     regrouped and reworded as one release, each linked to the commits that made it; Unreleased is left
     empty. It also adds the footer link
     `[vX.Y.Z]: https://github.com/snykk/go-rest-boilerplate/compare/vW...vX.Y.Z` from the previous version's
     tag `vW`. The section opens with one paragraph that sums up the release, which also becomes the tag's
     message, then follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/):

     ```text
     ## [vX.Y.Z] - YYYY-MM-DD

     One paragraph: what the release brings.

     ### Added
     - **What is new**: one line a reader can act on, then the detail. ([abc1234](https://github.com/snykk/go-rest-boilerplate/commit/<full hash>))

     ### Changed
     ### Removed
     ### Fixed
     ```

     Use only the headings the release needs, in Keep a Changelog's order. Write each entry for someone using
     the boilerplate, not as a list of commits, and end it with a link to the commits that made it, with the
     whole URL: GitHub does not turn a bare hash into a link inside a Markdown file. The topic branches are
     merged with merge commits, so the hashes stay valid on `master`.

3. Check the release branch. All of these must pass (AGENTS.md, Definition of done):

   ```sh
   go build ./... && go vet ./...
   go build -tags=integration ./... && go vet -tags=integration ./...
   make test test-integration lint generate-check openapi-check
   ```

   `bash .github/scripts/release.sh tag-message vX.Y.Z "<title>"` previews the message of the tag, and
   `bash .github/scripts/release.sh notes vX.Y.Z` the notes of the GitHub Release once the tag exists.

4. Push the topic branches and the release branch, and wait until the `CI` and `Security` workflows pass on the
   release branch:

   ```sh
   git push origin feat/x release/vX.Y.Z
   gh run list --branch release/vX.Y.Z
   gh run watch <run id> --exit-status
   ```

   `Security` can fail on code the release did not touch, when a vulnerability of a dependency was published
   since the last release. Upgrade the dependency on a topic branch of its own and merge it into the release.

5. Open a pull request from the release branch into `master`, titled `go-rest-boilerplate <what it brings>
   release`, such as `go-rest-boilerplate modular core release`:

   ```sh
   gh pr create --base master --head release/vX.Y.Z \
     --title "go-rest-boilerplate <what it brings> release" --body-file pr.md
   ```

   Its description says what the release brings, lists the topic branches it gathers, reports the checks of
   step 3 with the CI run of step 4, and names what is still open.

6. The owner reviews the pull request and merges it on GitHub with **Create a merge commit**, so that `master`
   keeps the release branch and its topic merges. The merge commit is titled after the pull request and its
   number, such as `go-rest-boilerplate modular core release (#1)`, with no body.

   The merge runs the `release` workflow (`.github/workflows/release.yml`). It puts the annotated tag `vX.Y.Z`
   on the merge commit, made of the pull request's title, a blank line and the paragraph that opens the
   version's changelog section, with `github-actions[bot]` as the tagger. It then publishes the GitHub
   Release, titled with the tag, whose notes are the changelog section followed by a link to the changes
   since the previous tag.

If the workflow fails after a merge, start it again once the cause is fixed: a run that finds its tag already
on the merge commit goes on to the release. To publish a tag made before the workflow existed, or to replace
a release's notes with its changelog section on `master`, run the workflow by hand:

```sh
gh workflow run release.yml -f tag=vX.Y.Z
```

A run by hand reads the changelog of the branch it starts from (a line's tag is published by hand from its
own branch: see Example lines).

## Example lines

An example line is a long-lived branch, `examples/<line>`, that shows the boilerplate built into a service. A
line is named in lower-case letters, digits and hyphens. It starts from a release tag on `master`, and it
receives only release merges: the pull request of a release branch, and nothing pushed to it directly. Its
releases are tagged `<line>/vX.Y.Z` and recorded in `CHANGELOG.<line>.md`, beside `CHANGELOG.md`, which stays
the record of `master`.

A line's minor version follows the `master` minor it is built on, and its patch counts its own releases. For a
line called `example` that starts from `v0.4.1`:

- `example/v0.4.0` is its first release, built on `v0.4.1`;
- a fix that only the example needs is `example/v0.4.1`;
- a sync with a later `master` release, `v0.5.0`, is `example/v0.5.0`.

Creating a line is the owner's decision, made once, from a release tag of `master`:

```sh
git push origin 'vX.Y.Z^{commit}:refs/heads/examples/<line>'
```

The `^{commit}` is needed because a branch cannot point at an annotated tag, and the plain form is refused.
From then on the repository's ruleset protects the line.

A line's release goes the way of a release on `master`, with these substitutions:

1. A line's topic branches start from `origin/examples/<line>`, not `master`. Create
   `release/<line>/vX.Y.Z` from `origin/examples/<line>`, and merge the finished topic branches into it with
   `--no-ff`:

   ```sh
   git fetch origin
   git switch -c release/example/v0.4.1 origin/examples/example
   ```

2. Close it as step 2 does, with `CHANGELOG.<line>.md` instead of `CHANGELOG.md`: the entries are under
   `## Unreleased` of that file, and the section `## [<line>/vX.Y.Z] - YYYY-MM-DD` takes them. Its link at
   the end of the file compares with the line's previous tag, or, for the first release of a line, with the
   `vX.Y.Z` it is built on (`[example/v0.4.0]: .../compare/v0.4.1...example/v0.4.0`). In the README,
   update the list of the line's releases in the example's own section, not the Versions table, which lists
   the releases of `master`.
3. Check the release branch as step 3 does. `bash .github/scripts/release.sh tag release/example/v0.4.1
   examples/example` prints the tag the merge will make, `example/v0.4.1`, and `tag-message` and `notes` take
   a line's tag the same way they take `vX.Y.Z`:

   ```sh
   bash .github/scripts/release.sh tag-message example/v0.4.1 "<title>"
   bash .github/scripts/release.sh notes example/v0.4.1
   ```

4. Push, wait for CI as step 4 does (CI runs on `examples/**` as well as on `master`), and open the pull
   request into `examples/<line>`:

   ```sh
   gh pr create --base examples/example --head release/example/v0.4.1 \
     --title "go-rest-boilerplate <what it brings> example release" --body-file pr.md
   ```

5. The owner merges it with **Create a merge commit**. The `release` workflow puts the annotated tag
   `<line>/vX.Y.Z` on the merge commit and publishes the GitHub Release from `CHANGELOG.<line>.md`. A line's
   release is never marked as the latest release: that stays the newest `vX.Y.Z` of `master`. Its notes link
   to the changes since the previous tag of the same line, or, for the first release of a line, since the
   `vX.Y.Z` tag it is built on.

   If the workflow fails, or to publish a tag made before it existed, run it by hand. A run by hand reads the
   changelog of the branch it starts from, so a line's tag is published from `examples/<line>`, which holds
   `CHANGELOG.<line>.md`, and never from `master`, where that file does not exist:

   ```sh
   gh workflow run release.yml --ref examples/<line> -f tag=<line>/vX.Y.Z
   ```

A sync takes a release of `master` into the line: merge its tag, never rebase the line, so that the line's
history and its tags stay as they were published. When the line needs nothing but the merge, merge the tag on
the release branch:

```sh
git switch -c release/example/v0.5.0 origin/examples/example
git merge --no-ff -m "Merge tag 'v0.5.0' into release/example/v0.5.0" v0.5.0
```

When the line must also adapt to the release, because its code no longer builds or a module takes up a new
capability, the merge goes on a topic of its own, which the adapting topics take:

1. `chore/sync-vX.Y.Z` starts from `origin/examples/<line>` and merges the tag without committing:

   ```sh
   git switch -c chore/sync-v0.5.0 origin/examples/example
   git merge --no-ff --no-commit v0.5.0
   ```

   Resolve any conflicts and fix whatever else the merge breaks, such as a call to a changed signature, until
   the `go build` and `go vet` lines in step 3 of "A release, step by step" pass, with and without
   `-tags=integration`. Stage the fixes with `git add`: a fix left unstaged stays out of the merge commit,
   which then does not build. Then conclude the merge, writing the body in the editor that `-e` opens with
   the subject filled in (a plain `git commit` would also fill in the tag's own message):

   ```sh
   git commit -e -m "Merge tag 'v0.5.0' into chore/sync-v0.5.0"
   ```

   The merge commit holds the resolutions and the fixes, so that every commit builds, even when the tag merges
   without a conflict. The body of its message names each resolution and each fix.

2. Commits on `chore/sync-vX.Y.Z` adapt what has no other home, such as tests that change with the release,
   and record the sync in `CHANGELOG.<line>.md`.
3. Each other adapting topic starts from `origin/examples/<line>` and merges `chore/sync-vX.Y.Z` into itself
   first, as a branch takes a dependency (see Branches).
4. The release branch merges `chore/sync-vX.Y.Z` first, then the other topics, each with `--no-ff`.

Either way, the release branch is then closed and merged like any other release of the line.

The weekly `examples` workflow checks every line against `master`: a line that would conflict fails the run,
which names the files, and a line that lags behind `master`'s newest version gets a warning, so either is
known before a sync is tried. Run it by hand with `gh workflow run examples.yml`. Before a release of
`master` is merged, run the same check locally on its pushed release branch:
`bash .github/scripts/examples.sh check origin/release/vX.Y.Z`.

The weekly run of the `Security` workflow scans every line beside `master`, and also runs by hand, with
`gh workflow run security.yml`. A line it fails takes the fix from its next sync, or in a release of its own
when that is far away.

After a line's release, the next release of `master` updates the line's row in the README's Examples table
and moves every link to the line's previous tag, in the README and the guides, to its new tag, after checking
that each linked path exists there. The line leaves that table and those links as `master` has them, so its
syncs merge.

## Repository settings

- Pull requests: merge commits are the way to merge a release; the default merge commit title is the pull
  request's title (GitHub appends ` (#N)`), with an empty message.
- `master`: protect it, requiring a pull request and green CI.
- The repository's ruleset protects `master` and `examples/**` alike against deletion and force-pushes.
