#!/bin/sh
msg=$(grep -v '^#' "$1" | sed '/^[[:space:]]*$/d')

case $msg in
  Merge\ * | Revert\ *) exit 0 ;;
esac

if [ "$(printf '%s\n' "$msg" | wc -l)" -ne 1 ]; then
  echo "commit message must be a single line"
  exit 1
fi

pattern='^(build|chore|ci|docs|feat|fix|perf|refactor|revert|style|test)(\([a-z0-9-]+\))?!?: [^ ].{0,71}$'
if ! printf '%s' "$msg" | grep -Eq "$pattern"; then
  echo "commit message must follow Conventional Commits: type(scope): subject, at most 72 characters"
  exit 1
fi
