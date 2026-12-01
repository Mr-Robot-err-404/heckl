#!/usr/bin/env bash
set -euo pipefail

mise=/usr/bin/mise
tools=(node@26.13.0 pnpm@10.33.4 go@1.27.1)

for tool in "${tools[@]}"; do
  if ! "$mise" where "$tool" >/dev/null 2>&1; then
    printf 'Missing editor prerequisite: %s. Run: mise install %s\n' "$tool" "${tools[*]}" >&2
    exit 1
  fi
done

export MISE_AUTO_INSTALL=false
export MISE_EXEC_AUTO_INSTALL=false
exec "$mise" exec "${tools[@]}" -- sh -eu -c '
  pnpm install --frozen-lockfile
  pnpm --recursive --filter="./packages/*" --filter="!@sensoteq/branding" run build
  go mod download
'
