# shellcheck shell=sh
# Pull request flow shared by merge-job and land (loaded with "."): the
# remote and repository, the required check, the scans before a push, push,
# pull request, waiting, merge and the fast-forward of main.
#
# The caller is in ROOT on main, runs with set -eu and defines:
#   prog            name for messages
#   fab, qgit, nl   as in merge-job
#   fail <note>     report, exit 1
#   pr_on_browser <note>  called before exit 3 when a human merges in the browser
# PR_KEEP (optional): more files of ROOT whose local state survives the
# fast-forward, besides factory/backlog.md and factory/board.json.
#
# The token is never touched: gh is only called, never asked for its
# login (no "gh auth token"), and the output of "gh auth status" is dropped.
# The URL of the remote is never printed: git errors are filtered.

PR_TARGET=main
PR_KEEP=${PR_KEEP:-}
pr_locked=0
# One folder per run in .cache of ROOT (fab reads files there, also in the
# Go image); parallel runs do not touch each other's files.
mkdir -p .cache
pr_dir=$(mktemp -d .cache/pr.XXXXXX)

pr_cleanup() {
  rm -rf "$pr_dir"
  if [ "$pr_locked" = 1 ]; then pr_unlock; fi
}
trap pr_cleanup EXIT

# pr_tmp <name>: prints the path of a new file in the folder of the run.
pr_tmp() { mktemp "$pr_dir/$1.XXXXXX"; }

# pr_init: PR_REMOTE and PR_REPO (owner/repo from the path of the remote
# URL; a host alias of ssh is fine). Exit 2 without them.
pr_init() {
  PR_REMOTE=${VOS_PR_REMOTE:-github}
  if ! pr_url=$(git remote get-url "$PR_REMOTE" 2>/dev/null); then
    # shellcheck disable=SC2154 # prog and nl come from the caller
    echo "$prog: kein Remote $PR_REMOTE (VOS_PR_REMOTE nennt ein anderes)" >&2
    exit 2
  fi
  if [ -n "${VOS_PR_REPO:-}" ]; then
    PR_REPO=$VOS_PR_REPO
  else
    PR_REPO=$(printf '%s\n' "$pr_url" | sed -e 's|/*$||' -e 's|\.git$||' -e 's|^[A-Za-z][A-Za-z0-9+.-]*://[^/]*/||' -e 's|^[^/:]*:||' |
      awk -F/ 'NF >= 2 { print $(NF-1) "/" $NF }')
  fi
  if ! printf '%s\n' "$PR_REPO" | grep -Eq '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'; then
    echo "$prog: owner/repo aus dem Remote $PR_REMOTE nicht erkennbar, VOS_PR_REPO setzen" >&2
    exit 2
  fi
}

# pr_git <git args>: git with the remote URL in its messages replaced by
# the name of the remote.
pr_git() {
  pr_err=$(pr_tmp git)
  pr_rc=0
  git "$@" 2>"$pr_err" || pr_rc=$?
  awk -v u="$pr_url" -v r="$PR_REMOTE" '{
    while (u != "" && (i = index($0, u)) > 0) $0 = substr($0, 1, i - 1) r substr($0, i + length(u))
    print
  }' "$pr_err" >&2
  rm -f "$pr_err"
  return "$pr_rc"
}

pr_fetch() {
  pr_git fetch -q "$PR_REMOTE" "$PR_TARGET" || fail "Abruf von $PR_REMOTE/$PR_TARGET fehlgeschlagen"
  PR_BASE=$(git rev-parse --verify "refs/remotes/$PR_REMOTE/$PR_TARGET")
}

# pr_contains <commit>: is it in main of the remote (after pr_fetch)?
pr_contains() { git merge-base --is-ancestor "$1" "$PR_BASE" 2>/dev/null; }

pr_lock() {
  pr_n=0
  until mkdir factory/.fab.lock 2>/dev/null; do
    pr_n=$((pr_n + 1))
    [ "$pr_n" -lt 50 ] || fail "factory/.fab.lock ist gesperrt; läuft kein anderes fab mehr, den Ordner löschen"
    sleep 0.2 2>/dev/null || sleep 1
  done
  pr_locked=1
}
pr_unlock() { rmdir factory/.fab.lock 2>/dev/null || true; pr_locked=0; }

# Files kept over the fast-forward wait in pr_keepdir as k%<path, / as %>
# (the prefix keeps dot folders visible to the glob); "ready" marks a
# complete set.
pr_keepdir=.cache/pr-keep

# pr_restore: writes back what pr_keep saved. Also run (under the lock) at
# the start, in case an earlier run stopped in between; an incomplete set
# is dropped, its files were not touched yet.
pr_restore() {
  [ -d "$pr_keepdir" ] || return 0
  for pr_k in "$pr_keepdir"/k%*; do
    [ -f "$pr_k" ] || continue
    if [ -f "$pr_keepdir/ready" ]; then
      pr_f=$(basename "$pr_k")
      pr_f=$(printf '%s' "${pr_f#k%}" | tr '%' '/')
      mkdir -p "$(dirname "$pr_f")"
      cp "$pr_k" "$pr_f" || return 1
    fi
    rm -f "$pr_k"
  done
  rm -f "$pr_keepdir/ready"
  rmdir "$pr_keepdir"
}

# pr_blob <commit> <path> <file>: the file in the commit, empty without it.
pr_blob() { git cat-file blob "$1:$2" > "$3" 2>/dev/null || : > "$3"; }

# pr_keep <base>: saves backlog, board and PR_KEEP for the fast-forward. A
# file without local changes is left alone: the fast-forward brings the
# remote state. A changed one is merged three ways, the local changes since
# <base> on top of main of the remote. <base> is the merged branch when its
# files came from ROOT (wrap-up of merge-job, land --files), else HEAD.
# Returns 1 on a conflict or error; nothing is changed then.
pr_keep() {
  pr_saved=""
  # shellcheck disable=SC2086 # paths of PR_KEEP are words
  for pr_f in factory/backlog.md factory/board.json $PR_KEEP; do
    [ -f "$pr_f" ] || continue
    pr_blob HEAD "$pr_f" "$pr_dir/head"
    ! cmp -s "$pr_f" "$pr_dir/head" || continue
    pr_k="k%$(printf '%s' "$pr_f" | tr '/' '%')"
    cp "$pr_f" "$pr_dir/$pr_k" || return 1
    pr_blob "$1" "$pr_f" "$pr_dir/base"
    pr_blob "$PR_BASE" "$pr_f" "$pr_dir/theirs"
    # Only changes on both sides need merge-file (which fails on binary
    # files): else the changed side wins.
    if cmp -s "$pr_dir/theirs" "$pr_dir/base" || cmp -s "$pr_dir/$pr_k" "$pr_dir/theirs"; then
      :
    elif cmp -s "$pr_dir/$pr_k" "$pr_dir/base"; then
      cp "$pr_dir/theirs" "$pr_dir/$pr_k" || return 1
    elif ! git merge-file -q "$pr_dir/$pr_k" "$pr_dir/base" "$pr_dir/theirs"; then
      echo "$prog: $pr_f: lokale Änderungen und $PR_REMOTE/$PR_TARGET ändern dieselben Zeilen. Lokal zusammenführen (Stand dort: git show $PR_REMOTE/$PR_TARGET:$pr_f), dann erneut aufrufen." >&2
      return 1
    fi
    pr_saved="$pr_saved $pr_k"
  done
  [ -n "$pr_saved" ] || return 0
  mkdir -p "$pr_keepdir"
  for pr_k in $pr_saved; do
    cp "$pr_dir/$pr_k" "$pr_keepdir/$pr_k" || { pr_restore; return 1; }
  done
  : > "$pr_keepdir/ready" || { pr_restore; return 1; }
  # Only with every copy safe do the files go back to HEAD.
  for pr_k in $pr_saved; do
    pr_f=$(printf '%s' "${pr_k#k%}" | tr '%' '/')
    if git cat-file -e "HEAD:$pr_f" 2>/dev/null; then git checkout -q HEAD -- "$pr_f"; else rm -f "$pr_f"; fi
  done
}

# pr_ff_main [<base>]: local main onto main of the remote, only as a
# fast-forward; local changes of backlog, board and PR_KEEP stay (pr_keep).
# Returns 2 if main has commits the remote lacks, 1 on other errors.
pr_ff_main() {
  [ "$(git rev-parse HEAD)" != "$PR_BASE" ] || return 0
  git merge-base --is-ancestor HEAD "$PR_BASE" || return 2
  pr_lock
  pr_ffrc=0
  pr_keep "${1:-HEAD}" || pr_ffrc=1
  if [ "$pr_ffrc" = 0 ]; then git merge -q --ff-only "$PR_BASE" || pr_ffrc=1; fi
  pr_restore || pr_ffrc=1
  pr_unlock
  return "$pr_ffrc"
}

# pr_sync_main [<base>]: main equal to or behind the remote, then
# fast-forward (<base> as for pr_keep).
pr_sync_main() {
  pr_rc=0
  pr_ff_main "${1:-HEAD}" || pr_rc=$?
  case $pr_rc in
    0) ;;
    2)
      echo "$prog: main hat Commits, die $PR_REMOTE/$PR_TARGET fehlen. Sie kommen nur per Pull Request dorthin:" >&2
      echo "$prog: in einen Branch legen (git branch <name>; git reset --keep $PR_REMOTE/$PR_TARGET) und factory/tools/land <name> aufrufen" >&2
      exit 2 ;;
    *) fail "main nicht auf $PR_REMOTE/$PR_TARGET vorgespult (Meldung oben)" ;;
  esac
}

# pr_start: writes back what a stopped run saved, then fetches.
pr_start() {
  pr_lock
  pr_restore || fail "$pr_keepdir nicht zurückgeschrieben"
  pr_unlock
  pr_fetch
}

# scan_history <range>: what a push publishes is every commit, not only
# the end state: patches, messages, author lines and file names of the
# range go through the private terms.
scan_history() {
  pr_hist=$(pr_tmp history)
  # --text: binary files too; first-parent diffs: what a merge commit
  # (a conflict resolution) adds; committer as well as author.
  qgit log -p --text --diff-merges=first-parent --format='%an %ae%n%cn %ce%n%B' "$@" > "$pr_hist" &&
    qgit log --format= --name-only --diff-merges=first-parent "$@" >> "$pr_hist" &&
    fab scan --private-only "$pr_hist" >/dev/null
}
history_hint() {
  echo "$prog: Ein privater Begriff steht in der Geschichte ($1): in einem Commit, einer Commit-Nachricht oder einem Dateinamen." >&2
  echo "$prog: Nur den Branch vor dem Push neu schreiben (im Worktree z. B. git rebase -i $PR_REMOTE/$PR_TARGET, die Stelle in jedem Commit entfernen); main nie umschreiben." >&2
}

# pr_scan_files <branch> <base>: scans what a push publishes, the files as
# committed on <branch>, not a working tree. Its factory files and the job
# reports it changes get the full scan, every other file changed since
# <base> the private terms (code holds made-up test data that the general
# patterns would flag).
pr_scan_files() {
  pr_tree=$(mktemp -d "$pr_dir/tree.XXXXXX")
  # Callers test the result, where set -e does not stop: return on errors.
  pr_full=$(qgit ls-tree -r --name-only "$1" -- factory) || return 2
  pr_reports=$(qgit diff --name-only --diff-filter=d "$2...$1" -- factory/jobs) || return 2
  pr_changed=$(qgit diff --name-only --diff-filter=d "$2...$1" -- . ':!factory/jobs') || return 2
  pr_full=$(printf '%s\n' "$pr_full" | grep -E '^factory/(.*\.md|board\.json)$' | grep -v '^factory/jobs/' || true)
  # shellcheck disable=SC2086 # one path per line, IFS is newline
  (
    # shellcheck disable=SC2154
    IFS=$nl; set -f
    for pr_p in $pr_full $pr_reports $pr_changed; do
      [ "$(git cat-file -t "$1:$pr_p")" = blob ] || continue
      mkdir -p "$pr_tree/$(dirname "$pr_p")"
      git cat-file blob "$1:$pr_p" > "$pr_tree/$pr_p" || exit 2
    done
    pr_full=$(printf '%s\n%s\n' "$pr_full" "$pr_reports" | sed -e '/^$/d' -e "s|^|$pr_tree/|")
    pr_changed=$(printf '%s\n' "$pr_changed" | sed -e '/^$/d' -e "s|^|$pr_tree/|")
    { [ -z "$pr_full" ] || fab scan --require-private $pr_full >/dev/null; } &&
      { [ -z "$pr_changed" ] || fab scan --private-only $pr_changed >/dev/null; }
  )
}

# pr_texts <title> <body>: PR_TITLE, PR_BODY (title and text of the pull
# request, subject and body of the merge commit) as a file in .cache, with
# the full scan before anything is pushed or opened.
pr_texts() {
  PR_TITLE=$1
  PR_BODY=$(pr_tmp body)
  printf '%s\n' "$2" > "$PR_BODY"
  pr_texts=$(pr_tmp texts)
  printf '%s\n\n%s\n' "$PR_TITLE" "$2" > "$pr_texts"
  fab scan --require-private "$pr_texts" >/dev/null || fail "Treffer der Prüfung auf Privates in Titel oder Text des Pull Requests (fab scan)"
}

pr_have_gh() { command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; }

# pr_checks: PR_CHECKS, the names of the required checks, one per line:
# VOS_PR_CHECK, git config vos.prCheck, else the rule
# required_status_checks of main. Never guessed: exit 2 without a name.
pr_checks() {
  pr_names=${VOS_PR_CHECK:-}
  [ -n "$pr_names" ] || pr_names=$(git config --get-all vos.prCheck 2>/dev/null || true)
  if [ -z "$pr_names" ]; then
    pr_rules=$(pr_tmp rules)
    if gh api "repos/$PR_REPO/rules/branches/$PR_TARGET" > "$pr_rules" 2>/dev/null; then
      pr_names=$(fab pr rules "$pr_rules") || pr_names=""
    fi
  fi
  PR_CHECKS=$(printf '%s\n' "$pr_names" | tr ',' '\n' | sed -e 's/^ *//' -e 's/ *$//' -e '/^$/d')
  if [ -z "$PR_CHECKS" ]; then
    echo "$prog: kein Pflicht-Check bekannt: weder VOS_PR_CHECK noch git config vos.prCheck noch eine Regel required_status_checks für $PR_TARGET. Nichts gemergt." >&2
    echo "$prog: Name des Checks eintragen: git config vos.prCheck <Name>" >&2
    exit 2
  fi
}

# pr_push <branch>: publishes the branch unless the remote has it already.
pr_push() {
  pr_remote_head=$(pr_git ls-remote --heads "$PR_REMOTE" "refs/heads/$1" | cut -f1) || fail "Branch auf $PR_REMOTE nicht lesbar"
  [ "$pr_remote_head" != "$(git rev-parse "refs/heads/$1")" ] || return 0
  pr_git push -q "$PR_REMOTE" "refs/heads/$1:refs/heads/$1" || fail "Push von $1 fehlgeschlagen"
}

# pr_browser <url>: a human merges in the browser; the next call sees it,
# but only after a merge commit (squash and rebase make new commits).
pr_browser() {
  pr_note='PR im Browser mit „Create a merge commit“ mergen: '$1
  echo "$prog: $pr_note" >&2
  pr_on_browser "$pr_note"
  exit 3
}

# pr_find <branch> <head>: PR_NUMBER, PR_STATE and PR_OID (its head) of the
# pull request of the branch from this repository (fab pr list), all
# empty without one.
pr_find() {
  pr_list=$(pr_tmp list)
  gh pr list --repo "$PR_REPO" --head "$1" --base "$PR_TARGET" --state all --limit 200 \
    --json number,state,headRefOid,isCrossRepository,headRepositoryOwner > "$pr_list" || fail "Pull Requests nicht lesbar (gh pr list)"
  pr_found=$(fab pr list "$pr_list" "${PR_REPO%%/*}" "$2") || fail "Pull Requests nicht lesbar (fab pr list)"
  PR_NUMBER=""; PR_STATE=""; PR_OID=""
  [ -z "$pr_found" ] || read -r PR_NUMBER PR_STATE PR_OID <<EOF
$pr_found
EOF
}

# pr_wait <sha>: 0 when every required check is green on the commit, 1 when
# one is red (PR_RED names it), 3 after VOS_PR_WAIT seconds.
pr_wait() {
  pr_poll=${VOS_PR_POLL:-15}
  pr_limit=${VOS_PR_WAIT:-1800}
  pr_t0=$(date +%s)
  while :; do
    pr_statuses=$(pr_tmp statuses)
    pr_runs=$(pr_tmp runs)
    pr_all=green
    # Statuses only add to the check runs: without an answer, none.
    gh api "repos/$PR_REPO/commits/$1/statuses?per_page=100" > "$pr_statuses" < /dev/null 2>/dev/null ||
      echo '[]' > "$pr_statuses"
    # One name per line; names may hold spaces.
    while IFS= read -r pr_name; do
      if ! gh api "repos/$PR_REPO/commits/$1/check-runs" -X GET -f "check_name=$pr_name" -f per_page=100 > "$pr_runs" < /dev/null; then
        echo "$prog: Checks nicht abrufbar, versuche es weiter" >&2
        pr_all=pending
        continue
      fi
      pr_state=$(fab pr check "$pr_name" "$pr_runs" "$pr_statuses" < /dev/null) || fail "Antwort zu den Checks nicht lesbar (fab pr check)"
      case $pr_state in
        green) ;;
        red) PR_RED=$pr_name; return 1 ;;
        *) pr_all=pending ;;
      esac
    done <<EOF
$PR_CHECKS
EOF
    rm -f "$pr_statuses" "$pr_runs"
    [ "$pr_all" != green ] || return 0
    [ $(($(date +%s) - pr_t0)) -lt "$pr_limit" ] || return 3
    sleep "$pr_poll"
  done
}

# pr_publish <branch>: after the scans. Pushes, opens or finds the one pull
# request of the branch, waits for the required checks and merges with a
# merge commit. Returns once the branch head is in main of the remote;
# otherwise ends the run (exit 1 via fail, 2 setup, 3 waiting).
pr_publish() {
  pr_head=$(git rev-parse --verify "refs/heads/$1")
  if ! pr_have_gh; then
    pr_push "$1"
    pr_browser "https://github.com/$PR_REPO/pull/new/$1"
  fi
  pr_checks
  pr_push "$1"
  pr_find "$1" "$pr_head"
  case $PR_STATE in
    OPEN)
      # An older head of ours is fine (GitHub catches up with the push);
      # anything else was pushed by someone else.
      git merge-base --is-ancestor "$PR_OID" "$pr_head" 2>/dev/null ||
        fail "Pull Request #$PR_NUMBER zeigt auf einen fremden Stand; prüfen, nichts gemergt" ;;
    MERGED) ;;
    CLOSED) fail "Pull Request #$PR_NUMBER ist geschlossen; wieder öffnen oder den Branch auf $PR_REMOTE löschen" ;;
    *)
      pr_created=$(gh pr create --repo "$PR_REPO" --base "$PR_TARGET" --head "$1" --title "$PR_TITLE" --body-file "$PR_BODY") ||
        fail "Pull Request nicht angelegt (gh pr create). Schon einer offen? Fork-PRs mit dem Branch-Namen $1 prüfen"
      PR_NUMBER=$(printf '%s\n' "$pr_created" | sed -n 's|.*/pull/\([0-9][0-9]*\)$|\1|p' | tail -n 1)
      [ -n "$PR_NUMBER" ] || fail "Nummer des neuen Pull Requests unbekannt" ;;
  esac
  pr_link="https://github.com/$PR_REPO/pull/$PR_NUMBER"
  echo "$prog: Pull Request $pr_link" >&2
  if [ "$PR_STATE" != MERGED ]; then
    pr_rc=0
    pr_wait "$pr_head" || pr_rc=$?
    case $pr_rc in
      0) ;;
      1) fail "Check rot: $PR_RED ($pr_link)" ;;
      *)
        echo "$prog: wartet auf die Checks von $pr_link; erneut aufrufen, um weiter zu warten" >&2
        exit 3 ;;
    esac
    # Never --squash, --rebase, --auto or --admin: a merge commit, and only
    # of the head the checks ran on.
    if ! gh pr merge "$PR_NUMBER" --repo "$PR_REPO" --merge --match-head-commit "$pr_head" \
      --subject "$PR_TITLE" --body "$(cat "$PR_BODY")"; then
      pr_fetch
      pr_contains "$pr_head" || pr_browser "$pr_link"
    fi
  fi
  pr_fetch
  pr_contains "$pr_head" || fail "gemergt, aber $(git rev-parse --short "$pr_head") fehlt in $PR_REMOTE/$PR_TARGET"
}

# pr_merge_commit <head>: short id of the merge commit on main of the
# remote that brought <head>, else of <head> itself.
pr_merge_commit() {
  pr_full=$(git rev-parse "$1")
  pr_m=$(git log --ancestry-path --merges --format='%H %P' "$pr_full..$PR_BASE" |
    awk -v h="$pr_full" '{ for (i = 2; i <= NF; i++) if ($i == h) m = $1 } END { print m }')
  git rev-parse --short "${pr_m:-$pr_full}"
}

# pr_delete_remote <branch>: removes the branch on the remote if it is there.
pr_delete_remote() {
  pr_there=$(pr_git ls-remote --heads "$PR_REMOTE" "refs/heads/$1") || return 1
  [ -n "$pr_there" ] || return 0
  pr_git push -q "$PR_REMOTE" --delete "$1"
}
