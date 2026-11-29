#!/usr/bin/env bash
# The check of the examples workflow (.github/workflows/examples.yml). It also runs locally, from a clone of
# the repository with origin fetched. It needs git 2.38 or newer (git merge-tree --write-tree). An example
# line is a branch examples/<line>, seen here as its remote-tracking ref origin/examples/<line>; RELEASING.md
# describes the lines and how a release of master is synced into them.
#
#   bash .github/scripts/examples.sh check [BASE]
#       Whether each example line still merges BASE, origin/master by default, one output line per example
#       line, in the order of their names:
#         ::error::examples/<line>: merging <BASE> conflicts in <files>
#             the merge of BASE into the line would conflict, in the files named;
#         ::warning::examples/<line> is behind <tag>; sync it through a release
#             the merge is clean, but the line lacks BASE's newest version tag vX.Y.Z (a line's own tag
#             <line>/vX.Y.Z never counts as a version);
#         examples/<line>: merges <BASE> cleanly
#             otherwise.
#       Without any line it prints "::notice::no example lines". The exit status is 1 when a line conflicts or
#       git fails on a line (such as one with an unrelated history, reported as ::error:: too), else 0: a line
#       that is behind still passes. A wrong argument or a BASE that is not a commit exits with 2. The merges
#       need no working tree and change no ref; git merge-tree only writes the merged trees to the object
#       store.
set -euo pipefail

usage() {
  echo "usage: $0 check [BASE]" >&2
  echo "  BASE is the commit that every example line must merge, origin/master by default" >&2
  exit 2
}

case "${1:-}" in
  check) ;;
  *) usage ;;
esac
[ $# -le 2 ] || usage
base="${2:-origin/master}"
case "$base" in
  -*) usage ;;
esac
if ! git rev-parse -q --verify "$base^{commit}" >/dev/null; then
  echo "$base is not a commit: fetch origin, or name a branch, a tag or a commit" >&2
  exit 2
fi

# A line's tag <line>/vX.Y.Z matches the pattern too, so tags with a slash are left out, as release.sh does.
tag="$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' --exclude '*/*' "$base" \
  2>/dev/null || true)"

lines="$(git for-each-ref --format='%(refname)' refs/remotes/origin/examples/)"
if [ -z "$lines" ]; then
  echo "::notice::no example lines"
  exit 0
fi

nl=$'\n'
failed=0
while IFS= read -r ref; do
  line="${ref#refs/remotes/origin/}"

  # merge-tree exits 1 on conflicts and prints the merged tree, then one conflicted file per line.
  status=0
  merged="$(git merge-tree --write-tree --name-only --no-messages "$ref" "$base")" || status=$?
  case "$status" in
    0) ;;
    1)
      files="${merged#*"$nl"}"
      echo "::error::$line: merging $base conflicts in ${files//"$nl"/, }"
      failed=1
      continue
      ;;
    *)
      echo "::error::$line: git merge-tree failed with exit status $status"
      failed=1
      continue
      ;;
  esac

  status=0
  if [ -n "$tag" ]; then
    git merge-base --is-ancestor "refs/tags/$tag" "$ref" || status=$?
  fi
  case "$status" in
    0) echo "$line: merges $base cleanly" ;;
    1) echo "::warning::$line is behind $tag; sync it through a release" ;;
    *)
      echo "::error::$line: git merge-base failed with exit status $status"
      failed=1
      ;;
  esac
done <<< "$lines"
exit "$failed"
