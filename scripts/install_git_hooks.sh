#!/usr/bin/env bash
set -euo pipefail

# Optional local Git pre-commit hook installer for repo-contracts-guard.
# Supports standard repos, git worktrees, and submodules via `git rev-parse --git-common-dir`.
# Runs scripts/check-docs-and-layout.py (and optional --extra-cmd) before each commit.
#
# Usage:
#   ./scripts/install-git-hooks.sh [--force | --uninstall] [--extra-cmd "<command>"]

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MARKER="# Managed by repo-contracts-guard install-git-hooks.sh"
FORCE=0
UNINSTALL=0
EXTRA_CMD=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --force)
            FORCE=1
            shift
            ;;
        --uninstall)
            UNINSTALL=1
            shift
            ;;
        --extra-cmd)
            if [[ $# -lt 2 ]]; then
                echo "ERROR: --extra-cmd requires a command string" >&2
                exit 2
            fi
            EXTRA_CMD="$2"
            shift 2
            ;;
        -h|--help)
            echo "Usage: scripts/install-git-hooks.sh [--force | --uninstall] [--extra-cmd \"<cmd>\"]"
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            exit 2
            ;;
    esac
done

if ! git -C "$ROOT_DIR" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    echo "ERROR: $ROOT_DIR is not a git repository (run git init first)." >&2
    exit 1
fi

CUSTOM_HOOKS_PATH="$(git -C "$ROOT_DIR" config --get core.hooksPath 2>/dev/null || true)"
GIT_COMMON_DIR="$(git -C "$ROOT_DIR" rev-parse --git-common-dir)"
if [[ "$GIT_COMMON_DIR" = /* ]]; then
    HOOK_PATH="$GIT_COMMON_DIR/hooks/pre-commit"
else
    HOOK_PATH="$ROOT_DIR/$GIT_COMMON_DIR/hooks/pre-commit"
fi

if [[ "$UNINSTALL" -eq 1 ]]; then
    if [[ -f "$HOOK_PATH" ]] && grep -qF "$MARKER" "$HOOK_PATH"; then
        rm "$HOOK_PATH"
        echo "==> Removed managed pre-commit hook at $HOOK_PATH"
    else
        echo "==> No managed pre-commit hook found at $HOOK_PATH (nothing removed)."
    fi
    exit 0
fi

if [[ ! -f "$ROOT_DIR/scripts/check-docs-and-layout.py" ]]; then
    echo "ERROR: $ROOT_DIR/scripts/check-docs-and-layout.py not found." >&2
    echo "Copy check_docs_and_layout.py to scripts/check-docs-and-layout.py (with hyphens) first." >&2
    exit 1
fi

if [[ -n "$CUSTOM_HOOKS_PATH" ]]; then
    echo "WARN: git config core.hooksPath is set to '$CUSTOM_HOOKS_PATH'; Git runs hooks from there instead of $HOOK_PATH." >&2
    echo "      Invoke scripts/check-docs-and-layout.py from your custom hooksPath or unset core.hooksPath." >&2
fi

if [[ -f "$HOOK_PATH" ]] && ! grep -qF "$MARKER" "$HOOK_PATH" && [[ "$FORCE" -ne 1 ]]; then
    echo "ERROR: Existing custom $HOOK_PATH found. Re-run with --force to overwrite." >&2
    exit 1
fi

mkdir -p "$(dirname "$HOOK_PATH")"

cat > "$HOOK_PATH" <<EOF
#!/usr/bin/env bash
$MARKER
set -euo pipefail

if [[ "\${SKIP_DOC_GUARDS:-0}" == "1" ]]; then
    echo "==> [pre-commit] Skipped because SKIP_DOC_GUARDS=1"
    exit 0
fi

ROOT_DIR="\$(git rev-parse --show-toplevel)"
cd "\$ROOT_DIR"

if [[ ! -f "scripts/check-docs-and-layout.py" ]]; then
    echo "==> [pre-commit] Skipped: scripts/check-docs-and-layout.py not present on this branch."
    exit 0
fi

echo "==> [pre-commit] Running repo contracts, TREE sync, link & anti-bloat guards..."
python3 scripts/check-docs-and-layout.py
EOF

if [[ -n "$EXTRA_CMD" ]]; then
    cat >> "$HOOK_PATH" <<EOF
echo "==> [pre-commit] Running extra project guard command..."
$EXTRA_CMD
EOF
fi

chmod +x "$HOOK_PATH"
echo "==> Installed pre-commit hook at $HOOK_PATH"
echo "    Bypass in an emergency with: SKIP_DOC_GUARDS=1 git commit ..."
