#!/usr/bin/env bash
# Helpers of the release workflow (.github/workflows/release.yml). All three also run locally, from the root of
# the repository, to preview a release. A TAG is either vX.Y.Z, a version of master, or <line>/vX.Y.Z, a
# release of the example line examples/<line>, where <line> is one path segment of lower-case letters, digits
# and hyphens. A version's changelog is CHANGELOG.md, a line's CHANGELOG.<line>.md.
#
#   bash .github/scripts/release.sh tag HEAD_REF BASE_REF
#       The tag that the merge of the pull request from HEAD_REF into BASE_REF makes: release/vX.Y.Z merged
#       into master is vX.Y.Z, and release/<line>/vX.Y.Z merged into examples/<line> is <line>/vX.Y.Z. Any
#       other pairing, a release branch into a base that is not its own, is an error on stderr, exit status 1.
#
#   bash .github/scripts/release.sh notes TAG
#       The notes of the GitHub Release: the tag's section of its changelog with its wrapped lines joined,
#       links to files of the repository pointed at the tag, then a link to the changes since the previous
#       tag: of a version, the previous version; of a line, its previous release, or for its first release
#       the newest version it was built on.
#
#   bash .github/scripts/release.sh tag-message TAG TITLE
#       The message of the annotated tag: TITLE, a blank line, and the first paragraph of the tag's section,
#       which sums up the release, on one line.
set -euo pipefail

repository="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-snykk/go-rest-boilerplate}"

# The changelog of a tag: CHANGELOG.md for vX.Y.Z, CHANGELOG.<line>.md for <line>/vX.Y.Z.
changelog() {
  case "$1" in
    */*) echo "CHANGELOG.${1%%/*}.md" ;;
    *) echo "CHANGELOG.md" ;;
  esac
}

# The lines of the changelog under the "## [TAG] - date" heading of a tag, up to the next "## " heading or
# the link definitions at the end (of either kind of tag), without the blank lines before them. awk reads to
# the end rather than exiting early, which would break the pipe for tr under pipefail once the changelog
# outgrows the pipe's buffer; index() matches the heading literally, since the dots of a version would match
# any character in a regular expression.
section() {
  tr -d '\r' < "$(changelog "$1")" | awk -v tag="$1" '
    /^## / {
      if (inside) done = 1
      else if (index($0, "## [" tag "]") == 1) { inside = 1; next }
    }
    /^\[([a-z0-9-]+\/)?v[0-9]+\.[0-9]+\.[0-9]+\]: / { if (inside) done = 1 }
    inside && !done { print }
  ' | sed -e '/./,$!d'
}

# GitHub shows a line break inside a paragraph of release notes as a break, so the notes join the lines that
# the changelog wraps: each paragraph and each list item becomes one line, while code blocks, headings,
# tables and quotes keep their lines.
unwrap() {
  awk '
    function flush() { if (buf != "") print buf; buf = "" }
    /^```/ { flush(); print; fence = !fence; next }
    fence { print; next }
    /^[[:space:]]*$/ { flush(); print ""; next }
    /^(#|\||>)/ { flush(); print; next }
    /^[[:space:]]*([-*+]|[0-9]+\.)[[:space:]]/ { flush(); buf = $0; next }
    {
      line = $0
      sub(/^[[:space:]]+/, "", line)
      buf = (buf == "" ? $0 : buf " " line)
    }
    END { flush() }
  '
}

usage() {
  echo "usage: $0 tag HEAD_REF BASE_REF | notes TAG | tag-message TAG TITLE" >&2
  echo "  TAG is vX.Y.Z or <line>/vX.Y.Z" >&2
  exit 2
}

# The tag that a release branch merged into a base makes, or an error: master takes release/vX.Y.Z, and
# examples/<line> takes release/<line>/vX.Y.Z of the same line.
tag_of() {
  local head="$1" base="$2" version='v[0-9]+\.[0-9]+\.[0-9]+'
  if [ "$base" = master ] && [[ "$head" =~ ^release/($version)$ ]]; then
    echo "${BASH_REMATCH[1]}"
    return 0
  fi
  if [[ "$head" =~ ^release/([a-z0-9-]+)/$version$ ]] && [ "$base" = "examples/${BASH_REMATCH[1]}" ]; then
    echo "${head#release/}"
    return 0
  fi
  echo "$head merged into $base makes no release: use release/vX.Y.Z into master, or release/<line>/vX.Y.Z into examples/<line>" >&2
  return 1
}

tag="${2:-}"
[ -n "$tag" ] || usage
case "${1:-}" in
  tag)
    [ -n "${3:-}" ] || usage
    tag_of "$tag" "$3"
    ;;
  notes)
    file="$(changelog "$tag")"
    notes="$(section "$tag")"
    if [ -z "$notes" ]; then
      echo "$file has no section for $tag: its heading is '## [$tag] - YYYY-MM-DD'" >&2
      exit 1
    fi
    # The newest tag of the same kind before this one; the first release of a line follows the version it
    # is built on.
    case "$tag" in
      */*)
        previous="$(git describe --tags --abbrev=0 --match "${tag%%/*}/v*" "${tag}^" 2>/dev/null || true)"
        [ -n "$previous" ] || previous="$(git describe --tags --abbrev=0 --match 'v[0-9]*' --exclude '*/*' "$tag" 2>/dev/null || true)"
        ;;
      *) previous="$(git describe --tags --abbrev=0 --match 'v[0-9]*' --exclude '*/*' "${tag}^" 2>/dev/null || true)" ;;
    esac
    # A link such as (RELEASING.md) would be read relative to the release page; point it at the file as the
    # tag has it.
    printf '%s\n' "$notes" | unwrap | sed -E "s|\]\(([^):#][^):]*)\)|](${repository}/blob/${tag}/\1)|g"
    if [ -n "$previous" ]; then
      printf '\n**Full Changelog**: %s/compare/%s...%s\n' "$repository" "$previous" "$tag"
    fi
    ;;
  tag-message)
    title="${3:-}"
    [ -n "$title" ] || usage
    summary="$(section "$tag" | sed -e '/^$/,$d' | tr '\n' ' ' | sed -e 's/`//g' -e 's/  */ /g' -e 's/ $//')"
    case "$summary" in
      "" | "#"*)
        echo "$(changelog "$tag") has no paragraph that sums up $tag" >&2
        exit 1
        ;;
    esac
    printf '%s\n\n%s\n' "$title" "$summary"
    ;;
  *)
    usage
    ;;
esac
