#!/usr/bin/env bash

set -euo pipefail

PACKAGE="@yukino.js/yukino"
NODE_REQUIREMENT="22.19+ on the 22.x line or 24+"

info() { printf '\033[36m[info]\033[0m  %s\n' "$*"; }
warn() { printf '\033[33m[warn]\033[0m  %s\n' "$*"; }
err() { printf '\033[31m[err]\033[0m  %s\n' "$*" >&2; }
ok() { printf '\033[32m[ok]\033[0m  %s\n' "$*"; }

usage() {
	cat <<EOF
Usage: bash install.sh [--version=X.Y.Z | --tag=NAME | --uninstall]

  No options    Install $PACKAGE@latest globally with npm
  --version=    Pin a release, optionally prefixed with v
  --tag=        Select a published npm dist-tag
  --alpha, --beta, --rc, --canary, --nightly, --dev
                Shortcuts for the corresponding dist-tags
  --uninstall   Remove the npm package and keep user data
  --help, -h    Show this help

Requires Node.js $NODE_REQUIREMENT and npm.
EOF
}

if (( $# > 1 )); then
	err "Choose only one option. See --help."
	exit 1
fi

target=latest
case "${1-}" in
--help | -h) usage; exit 0 ;;
--uninstall) target="" ;;
--version=*)
	target="${1#--version=}"
	target="${target#v}"
	if [[ ! $target =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$ ]]; then
		err "Expected --version=X.Y.Z with optional prerelease and build metadata."
		exit 1
	fi
	;;
--alpha | --beta | --rc | --canary | --nightly | --dev) target="${1#--}" ;;
--tag=*)
	target="${1#--tag=}"
	if [[ ! $target =~ ^[a-zA-Z_][a-zA-Z0-9._-]*$ ]]; then
		err "Invalid npm dist-tag. See --help."
		exit 1
	fi
	;;
*)
	if (( $# )); then
		err "Unknown option: $1. See --help."
		exit 1
	fi
	;;
esac

if ! command -v npm >/dev/null 2>&1; then
	err "npm not found. Install Node.js with npm from https://nodejs.org/"
	exit 1
fi

if [[ -z $target ]]; then
	npm uninstall -g "$PACKAGE"
	ok "Yukino uninstalled. User data retained."
	exit 0
fi

if ! command -v node >/dev/null 2>&1; then
	err "Node.js not found. Install Node.js $NODE_REQUIREMENT first:"
	err "  https://nodejs.org/  or  brew install node@24"
	exit 1
fi
NODE_VERSION="$(node -p 'process.versions.node')"
if ! node -e 'const [major,minor]=process.versions.node.split(".").map(Number); if (!(major >= 24 || (major === 22 && minor >= 19)) || typeof require("node:module").registerHooks !== "function") process.exit(1)'; then
	err "Node.js $NODE_VERSION detected, need $NODE_REQUIREMENT. Please upgrade."
	exit 1
fi

: "${HOME:?Set HOME to your home directory before installing}"
info "Installing $PACKAGE@$target globally..."
npm install -g "$PACKAGE@$target" --registry=https://registry.npmjs.org/

CONFIG_DIR="$HOME/.yukino"
CONFIG_FILE="$CONFIG_DIR/config.yaml"
if [[ -L $CONFIG_DIR || -L $CONFIG_FILE ]]; then
	err "Yukino requires a real config directory and file. Check $CONFIG_FILE."
	exit 1
elif [[ -f $CONFIG_FILE ]]; then
	info "Keeping existing config at $CONFIG_FILE."
elif [[ -e $CONFIG_FILE ]]; then
	err "Cannot create config at $CONFIG_FILE. Check the existing path."
	exit 1
else
	(
		umask 077
		set -C
		mkdir -p "$CONFIG_DIR"
		cat >"$CONFIG_FILE" <<'EOF'
permission_mode: default
providers: []
default_provider: 0
enable_memory: false
enable_coordinator_mode: false
code_mode:
  mode: off
  inline_budget: 12000
mcp_servers: []
hooks: []
sandbox:
  enabled: false
  auto_allow: false
  network_enabled: true
EOF
	)
	ok "Wrote default config to $CONFIG_FILE"
fi

if command -v yukino >/dev/null 2>&1; then
	ok "Run 'yukino' to start. Use /login to configure a provider."
else
	warn "Installed Yukino. Add the bin directory under 'npm prefix -g' to PATH, then run yukino."
fi
