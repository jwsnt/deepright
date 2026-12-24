#!/bin/bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNTIME_DIR="${MCP_RUNTIME_DIR:-$ROOT_DIR}"
RUN_DIR="${MCP_RUN_DIR:-$RUNTIME_DIR/.run}"
MODERN_PORT=8000
LEGACY_PORT=$((MODERN_PORT - 1))
MODERN_INSPECTOR_PORT=6274
LEGACY_INSPECTOR_PORT=$((MODERN_INSPECTOR_PORT - 1))
LEGACY_INSPECTOR_SANDBOX_PORT=$((LEGACY_INSPECTOR_PORT - 1))
STDIO_INSPECTOR_PORT=$((MODERN_INSPECTOR_PORT + 2))
STDIO_INSPECTOR_SANDBOX_PORT=$((STDIO_INSPECTOR_PORT + 1))
STDIO_INSPECTOR_APP_ORIGIN_PORT=$((STDIO_INSPECTOR_PORT + 3))
MODERN_PYTHON="$RUNTIME_DIR/.venv/bin/python"
LEGACY_PYTHON="$RUNTIME_DIR/.venv-legacy/bin/python"
SERVER_SCRIPT="$ROOT_DIR/server.py"
LEGACY_SERVER_SCRIPT="$ROOT_DIR/legacy_server.py"
STDIO_SERVER_SCRIPT="$ROOT_DIR/stdio_server.py"
SMOKE_TEST_SCRIPT="$ROOT_DIR/mcp_smoke_test.py"
SERVER_LOG="$RUN_DIR/mcp-server.log"
LEGACY_SERVER_LOG="$RUN_DIR/mcp-legacy-server.log"
INSPECTOR_LOG="$RUN_DIR/inspector-web.log"
LEGACY_INSPECTOR_LOG="$RUN_DIR/inspector-legacy-web.log"
STDIO_INSPECTOR_LOG="$RUN_DIR/inspector-stdio-web.log"
STDIO_INSPECTOR_CONFIG="$RUN_DIR/inspector-stdio.json"
SERVER_PID_FILE="$RUN_DIR/mcp-server.pid"
LEGACY_SERVER_PID_FILE="$RUN_DIR/mcp-legacy-server.pid"
INSPECTOR_LAUNCHER_PID_FILE="$RUN_DIR/inspector-launcher.pid"
INSPECTOR_WEB_PID_FILE="$RUN_DIR/inspector-web.pid"
INSPECTOR_URL_FILE="$RUN_DIR/inspector-url"
LEGACY_INSPECTOR_LAUNCHER_PID_FILE="$RUN_DIR/inspector-legacy-launcher.pid"
LEGACY_INSPECTOR_WEB_PID_FILE="$RUN_DIR/inspector-legacy-web.pid"
LEGACY_INSPECTOR_URL_FILE="$RUN_DIR/inspector-legacy-url"
STDIO_INSPECTOR_LAUNCHER_PID_FILE="$RUN_DIR/inspector-stdio-launcher.pid"
STDIO_INSPECTOR_WEB_PID_FILE="$RUN_DIR/inspector-stdio-web.pid"
STDIO_INSPECTOR_URL_FILE="$RUN_DIR/inspector-stdio-url"
NODE_HOME="${MCP_NODE_HOME:-${HOME}/.local/node-v22.24.0}"

usage() {
  echo "Usage: $0 {start|stop|status|test}"
}

read_pid() {
  local file="$1"
  if [[ -f "$file" ]]; then
    tr -dc '0-9' < "$file"
  fi
}

is_running() {
  local pid="$1"
  local state
  [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null || return 1
  state="$(ps -p "$pid" -o stat= 2>/dev/null | awk '{print $1}')"
  [[ -n "$state" && "$state" != Z* ]]
}

is_managed_process() {
  local kind="$1"
  local pid="$2"
  local command
  is_running "$pid" || return 1
  command="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  case "$kind" in
    server) [[ "$command" == *"$SERVER_SCRIPT"* || "$command" == *"$RUNTIME_DIR/server.py"* || "$command" == *"$RUNTIME_DIR/.venv/bin/string-length-mcp"* ]] ;;
    legacy) [[ "$command" == *"$LEGACY_SERVER_SCRIPT"* || "$command" == *"$RUNTIME_DIR/legacy_server.py"* ]] ;;
    modern_inspector) [[ "$command" == *"@modelcontextprotocol/inspector@latest --web --config $ROOT_DIR/inspector-modern.json"* || "$command" == *"inspector --web --config $ROOT_DIR/inspector-modern.json"* || "$command" == *"@modelcontextprotocol/inspector@latest --web --config $RUNTIME_DIR/inspector-modern.json"* || "$command" == *"inspector --web --config $RUNTIME_DIR/inspector-modern.json"* || "$command" == *"@modelcontextprotocol/inspector@latest --web --server-url http://localhost:$MODERN_PORT/mcp"* || "$command" == *"inspector --web --server-url http://localhost:$MODERN_PORT/mcp"* ]] ;;
    legacy_inspector) [[ "$command" == *"@modelcontextprotocol/inspector@latest --web --config $ROOT_DIR/inspector-legacy.json"* || "$command" == *"inspector --web --config $ROOT_DIR/inspector-legacy.json"* || "$command" == *"@modelcontextprotocol/inspector@latest --web --config $RUNTIME_DIR/inspector-legacy.json"* || "$command" == *"inspector --web --config $RUNTIME_DIR/inspector-legacy.json"* || "$command" == *"@modelcontextprotocol/inspector@latest --web --server-url http://127.0.0.1:$LEGACY_PORT/mcp"* || "$command" == *"inspector --web --server-url http://127.0.0.1:$LEGACY_PORT/mcp"* || "$command" == *"@modelcontextprotocol/inspector@latest --web --server-url http://127.0.0.1:$LEGACY_PORT/sse"* || "$command" == *"inspector --web --server-url http://127.0.0.1:$LEGACY_PORT/sse"* ]] ;;
    stdio_inspector) [[ "$command" == *"@modelcontextprotocol/inspector@latest --web --config $STDIO_INSPECTOR_CONFIG"* || "$command" == *"inspector --web --config $STDIO_INSPECTOR_CONFIG"* ]] ;;
    *) return 1 ;;
  esac
}

port_pids() {
  local port="$1"
  lsof -tiTCP:"$port" -sTCP:LISTEN 2>/dev/null || true
}

is_service_ready() {
  local kind="$1"
  local pid="$2"
  local port="$3"
  is_managed_process "$kind" "$pid" && [[ -n "$(port_pids "$port")" ]]
}

is_stdio_inspector_ready() {
  local pid="$1"
  is_managed_process stdio_inspector "$pid" && \
    [[ -n "$(port_pids "$STDIO_INSPECTOR_PORT")" ]] && \
    [[ -n "$(port_pids "$STDIO_INSPECTOR_SANDBOX_PORT")" ]] && \
    [[ -n "$(port_pids "$STDIO_INSPECTOR_APP_ORIGIN_PORT")" ]]
}

read_inspector_url() {
  local log_file="$1"
  local port="$2"
  grep -Eo "http://(127\\.0\\.0\\.1|localhost):${port}/?\\?MCP_(PROXY_AUTH_TOKEN|INSPECTOR_API_TOKEN)=[^[:space:]]+" "$log_file" 2>/dev/null | head -1 || true
}

write_stdio_inspector_config() {
  "$MODERN_PYTHON" - "$STDIO_INSPECTOR_CONFIG" "$MODERN_PYTHON" "$STDIO_SERVER_SCRIPT" "$ROOT_DIR" <<'PY'
import json
import os
import sys

destination, command, script, working_directory = sys.argv[1:]
working_directory = os.path.abspath(working_directory)
python_path = os.path.abspath(command)
script_path = os.path.relpath(os.path.abspath(script), working_directory)
try:
    python_command = os.path.relpath(python_path, working_directory)
except ValueError:
    python_command = python_path
config = {
    "mcpServers": {
        "string-length-stdio": {
            "type": "stdio",
            "command": python_command,
            "args": [script_path],
            "cwd": ".",
            "protocolEra": "modern",
        }
    }
}
with open(destination, "w", encoding="utf-8") as output:
    json.dump(config, output, indent=2)
    output.write("\n")
PY
  chmod 600 "$STDIO_INSPECTOR_CONFIG"
}

kill_tree() {
  local pid="$1"
  local child
  local children
  is_running "$pid" || return 0
  children="$(ps -axo pid=,ppid= | awk -v parent="$pid" '$2 == parent {print $1}')"
  for child in $children; do
    kill_tree "$child"
  done
  kill -TERM "$pid" 2>/dev/null || true
  for _ in $(seq 1 30); do
    is_running "$pid" || return 0
    sleep 0.1
  done
  kill -KILL "$pid" 2>/dev/null || true
}

stop_services() {
  local modern_inspector_pid
  local modern_launcher_pid
  local legacy_inspector_pid
  local legacy_launcher_pid
  local stdio_inspector_pid
  local stdio_launcher_pid
  local server_pid
  local legacy_server_pid

  modern_inspector_pid="$(read_pid "$INSPECTOR_WEB_PID_FILE")"
  modern_launcher_pid="$(read_pid "$INSPECTOR_LAUNCHER_PID_FILE")"
  legacy_inspector_pid="$(read_pid "$LEGACY_INSPECTOR_WEB_PID_FILE")"
  legacy_launcher_pid="$(read_pid "$LEGACY_INSPECTOR_LAUNCHER_PID_FILE")"
  stdio_inspector_pid="$(read_pid "$STDIO_INSPECTOR_WEB_PID_FILE")"
  stdio_launcher_pid="$(read_pid "$STDIO_INSPECTOR_LAUNCHER_PID_FILE")"
  server_pid="$(read_pid "$SERVER_PID_FILE")"
  legacy_server_pid="$(read_pid "$LEGACY_SERVER_PID_FILE")"

  if is_managed_process legacy_inspector "$legacy_launcher_pid"; then
    kill_tree "$legacy_launcher_pid"
  fi
  if [[ "$legacy_inspector_pid" != "$legacy_launcher_pid" ]] && is_managed_process legacy_inspector "$legacy_inspector_pid"; then
    kill_tree "$legacy_inspector_pid"
  fi
  if is_managed_process stdio_inspector "$stdio_launcher_pid"; then
    kill_tree "$stdio_launcher_pid"
  fi
  if [[ "$stdio_inspector_pid" != "$stdio_launcher_pid" ]] && is_managed_process stdio_inspector "$stdio_inspector_pid"; then
    kill_tree "$stdio_inspector_pid"
  fi
  if is_managed_process modern_inspector "$modern_launcher_pid"; then
    kill_tree "$modern_launcher_pid"
  fi
  if [[ "$modern_inspector_pid" != "$modern_launcher_pid" ]] && is_managed_process modern_inspector "$modern_inspector_pid"; then
    kill_tree "$modern_inspector_pid"
  fi
  if is_managed_process server "$server_pid"; then
    kill_tree "$server_pid"
  fi
  if is_managed_process legacy "$legacy_server_pid"; then
    kill_tree "$legacy_server_pid"
  fi

  rm -f "$INSPECTOR_WEB_PID_FILE" "$INSPECTOR_LAUNCHER_PID_FILE" "$INSPECTOR_URL_FILE" \
    "$LEGACY_INSPECTOR_WEB_PID_FILE" "$LEGACY_INSPECTOR_LAUNCHER_PID_FILE" "$LEGACY_INSPECTOR_URL_FILE" \
    "$STDIO_INSPECTOR_WEB_PID_FILE" "$STDIO_INSPECTOR_LAUNCHER_PID_FILE" "$STDIO_INSPECTOR_URL_FILE" "$STDIO_INSPECTOR_CONFIG" \
    "$SERVER_PID_FILE" "$LEGACY_SERVER_PID_FILE"
  echo "Stopped both HTTP MCP servers and all three Inspector Web instances."
}

show_status() {
  local server_pid
  local legacy_server_pid
  local modern_inspector_pid
  local modern_inspector_url
  local legacy_inspector_pid
  local legacy_inspector_url
  local stdio_inspector_pid
  local stdio_inspector_url

  server_pid="$(read_pid "$SERVER_PID_FILE")"
  legacy_server_pid="$(read_pid "$LEGACY_SERVER_PID_FILE")"
  modern_inspector_pid="$(read_pid "$INSPECTOR_WEB_PID_FILE")"
  legacy_inspector_pid="$(read_pid "$LEGACY_INSPECTOR_WEB_PID_FILE")"
  stdio_inspector_pid="$(read_pid "$STDIO_INSPECTOR_WEB_PID_FILE")"
  if is_service_ready server "$server_pid" "$MODERN_PORT"; then
    echo "Modern MCP server: running (PID $server_pid) at http://localhost:$MODERN_PORT/mcp"
  else
    echo "Modern MCP server: stopped"
  fi
  if is_service_ready legacy "$legacy_server_pid" "$LEGACY_PORT"; then
    echo "Legacy FastMCP server: running (PID $legacy_server_pid) at http://127.0.0.1:$LEGACY_PORT/mcp (Streamable HTTP, protocol era legacy)"
  else
    echo "Legacy FastMCP server: stopped"
  fi
  if is_service_ready modern_inspector "$modern_inspector_pid" "$MODERN_INSPECTOR_PORT"; then
    modern_inspector_url="$(cat "$INSPECTOR_URL_FILE" 2>/dev/null || true)"
    echo "Modern Inspector Web: running (PID $modern_inspector_pid) at http://127.0.0.1:$MODERN_INSPECTOR_PORT, 2 configured Streamable HTTP services (protocol era modern)"
    echo "  Services: http://127.0.0.1:$MODERN_PORT/mcp, http://127.0.0.1:9997"
    [[ -n "$modern_inspector_url" ]] && echo "Modern Inspector URL: $modern_inspector_url"
  else
    echo "Modern Inspector Web: stopped"
  fi
  if is_service_ready legacy_inspector "$legacy_inspector_pid" "$LEGACY_INSPECTOR_PORT"; then
    legacy_inspector_url="$(cat "$LEGACY_INSPECTOR_URL_FILE" 2>/dev/null || true)"
    echo "Legacy Inspector Web: running (PID $legacy_inspector_pid) at http://127.0.0.1:$LEGACY_INSPECTOR_PORT, 2 configured Streamable HTTP services (protocol era legacy)"
    echo "  Services: http://127.0.0.1:$LEGACY_PORT/mcp, http://127.0.0.1:9997"
    [[ -n "$legacy_inspector_url" ]] && echo "Legacy Inspector URL: $legacy_inspector_url"
  else
    echo "Legacy Inspector Web: stopped"
  fi
  if is_stdio_inspector_ready "$stdio_inspector_pid"; then
    stdio_inspector_url="$(cat "$STDIO_INSPECTOR_URL_FILE" 2>/dev/null || true)"
    echo "stdio MCP service: configured (Inspector launches it over stdio when connected; no HTTP port or headers)"
    echo "stdio Inspector Web: running (PID $stdio_inspector_pid) at http://127.0.0.1:$STDIO_INSPECTOR_PORT"
    [[ -n "$stdio_inspector_url" ]] && echo "stdio Inspector URL: $stdio_inspector_url"
  else
    echo "stdio Inspector Web: stopped"
  fi
}

start_services() {
  local server_pid
  local legacy_server_pid
  local modern_inspector_pid
  local modern_launcher_pid
  local modern_inspector_url
  local legacy_inspector_pid
  local legacy_launcher_pid
  local legacy_inspector_url
  local stdio_inspector_pid
  local stdio_launcher_pid
  local stdio_inspector_url
  local attempt

  server_pid="$(read_pid "$SERVER_PID_FILE")"
  legacy_server_pid="$(read_pid "$LEGACY_SERVER_PID_FILE")"
  modern_inspector_pid="$(read_pid "$INSPECTOR_WEB_PID_FILE")"
  legacy_inspector_pid="$(read_pid "$LEGACY_INSPECTOR_WEB_PID_FILE")"
  stdio_inspector_pid="$(read_pid "$STDIO_INSPECTOR_WEB_PID_FILE")"
  if is_service_ready server "$server_pid" "$MODERN_PORT" && \
      is_service_ready legacy "$legacy_server_pid" "$LEGACY_PORT" && \
      is_service_ready modern_inspector "$modern_inspector_pid" "$MODERN_INSPECTOR_PORT" && \
      is_service_ready legacy_inspector "$legacy_inspector_pid" "$LEGACY_INSPECTOR_PORT" && \
      is_stdio_inspector_ready "$stdio_inspector_pid"; then
    show_status
    echo "Both HTTP MCP servers and all three Inspector Web instances are already running."
    return 0
  fi

  if [[ ! -x "$MODERN_PYTHON" ]] || [[ ! -f "$SERVER_SCRIPT" ]] || [[ ! -f "$STDIO_SERVER_SCRIPT" ]]; then
    echo "Modern/stdio MCP runtime or server script is missing. Create $RUNTIME_DIR/.venv and install the dependency from pyproject.toml." >&2
    exit 1
  fi
  if [[ ! -x "$LEGACY_PYTHON" ]] || ! "$LEGACY_PYTHON" -c 'import fastmcp' >/dev/null 2>&1; then
    echo "FastMCP's legacy environment is missing. Create $RUNTIME_DIR/.venv-legacy and install $ROOT_DIR/requirements-legacy.txt." >&2
    exit 1
  fi
  if [[ ! -x "$NODE_HOME/bin/node" || ! -x "$NODE_HOME/bin/npx" ]]; then
    echo "Node.js 22.23.4+ is required. Expected it under $NODE_HOME (or set MCP_NODE_HOME)." >&2
    exit 1
  fi
  if ! "$NODE_HOME/bin/node" -e 'const [a,b,c]=process.versions.node.split(".").map(Number);process.exit((a===22&&((b>23)||(b===23&&c>=4)))||(a===24&&((b>22)||(b===22&&c>=1)))||(a>=26&&((b>12)||(b===12&&c>=1)))?0:1)'; then
    echo "Unsupported Node.js version: $("$NODE_HOME/bin/node" --version). Inspector 2.x needs 22.23.4+, 24.22.1+, or 26.12.1+." >&2
    exit 1
  fi

  mkdir -p "$RUN_DIR"
  chmod 700 "$RUN_DIR"
  umask 077

  if ! is_service_ready server "$server_pid" "$MODERN_PORT" && [[ -n "$(port_pids "$MODERN_PORT")" ]]; then
    echo "Port $MODERN_PORT is already in use; stop that process before starting this MCP server." >&2
    exit 1
  fi
  if ! is_service_ready legacy "$legacy_server_pid" "$LEGACY_PORT" && [[ -n "$(port_pids "$LEGACY_PORT")" ]]; then
    echo "Port $LEGACY_PORT is already in use; stop that process before starting the legacy server." >&2
    exit 1
  fi
  if ! is_service_ready modern_inspector "$modern_inspector_pid" "$MODERN_INSPECTOR_PORT" && \
      [[ -n "$(port_pids "$MODERN_INSPECTOR_PORT")" ]]; then
    echo "Port $MODERN_INSPECTOR_PORT is already in use; stop that Inspector before starting this one." >&2
    exit 1
  fi
  if ! is_service_ready legacy_inspector "$legacy_inspector_pid" "$LEGACY_INSPECTOR_PORT" && \
      [[ -n "$(port_pids "$LEGACY_INSPECTOR_PORT")" ]]; then
    echo "Port $LEGACY_INSPECTOR_PORT is already in use; stop that Inspector before starting this one." >&2
    exit 1
  fi
  if ! is_service_ready legacy_inspector "$legacy_inspector_pid" "$LEGACY_INSPECTOR_PORT" && \
      [[ -n "$(port_pids "$LEGACY_INSPECTOR_SANDBOX_PORT")" ]]; then
    echo "Port $LEGACY_INSPECTOR_SANDBOX_PORT is already in use; free it before starting the legacy Inspector." >&2
    exit 1
  fi
  if ! is_stdio_inspector_ready "$stdio_inspector_pid" && [[ -n "$(port_pids "$STDIO_INSPECTOR_PORT")" ]]; then
    echo "Port $STDIO_INSPECTOR_PORT is already in use; stop that Inspector before starting the stdio Inspector." >&2
    exit 1
  fi
  if ! is_stdio_inspector_ready "$stdio_inspector_pid" && [[ -n "$(port_pids "$STDIO_INSPECTOR_SANDBOX_PORT")" ]]; then
    echo "Port $STDIO_INSPECTOR_SANDBOX_PORT is already in use; free it before starting the stdio Inspector." >&2
    exit 1
  fi
  if ! is_stdio_inspector_ready "$stdio_inspector_pid" && [[ -n "$(port_pids "$STDIO_INSPECTOR_APP_ORIGIN_PORT")" ]]; then
    echo "Port $STDIO_INSPECTOR_APP_ORIGIN_PORT is already in use; free it before starting the stdio Inspector." >&2
    exit 1
  fi

  if ! is_service_ready server "$server_pid" "$MODERN_PORT"; then
    if is_managed_process server "$server_pid"; then
      kill_tree "$server_pid"
    fi
    : > "$SERVER_LOG"
    nohup "$MODERN_PYTHON" "$SERVER_SCRIPT" >> "$SERVER_LOG" 2>&1 < /dev/null &
    server_pid=$!
    echo "$server_pid" > "$SERVER_PID_FILE"
    echo "Starting MCP server..."
    for attempt in $(seq 1 40); do
      if ! is_managed_process server "$server_pid"; then
        echo "MCP server failed to start. See $SERVER_LOG" >&2
        tail -40 "$SERVER_LOG" >&2
        exit 1
      fi
      if grep -q 'Uvicorn running on' "$SERVER_LOG"; then
        break
      fi
      sleep 0.5
    done
    if ! grep -q 'Uvicorn running on' "$SERVER_LOG"; then
      echo "Timed out waiting for the MCP server. See $SERVER_LOG" >&2
      exit 1
    fi
  fi

  if ! is_service_ready legacy "$legacy_server_pid" "$LEGACY_PORT"; then
    if is_managed_process legacy "$legacy_server_pid"; then
      kill_tree "$legacy_server_pid"
    fi
    : > "$LEGACY_SERVER_LOG"
    MCP_LEGACY_PORT="$LEGACY_PORT" nohup "$LEGACY_PYTHON" "$LEGACY_SERVER_SCRIPT" >> "$LEGACY_SERVER_LOG" 2>&1 < /dev/null &
    legacy_server_pid=$!
    echo "$legacy_server_pid" > "$LEGACY_SERVER_PID_FILE"
    echo "Starting legacy FastMCP server on Streamable HTTP..."
    for attempt in $(seq 1 40); do
      if ! is_managed_process legacy "$legacy_server_pid"; then
        echo "Legacy FastMCP server failed to start. See $LEGACY_SERVER_LOG" >&2
        tail -40 "$LEGACY_SERVER_LOG" >&2
        exit 1
      fi
      if grep -q 'Uvicorn running on' "$LEGACY_SERVER_LOG"; then
        break
      fi
      sleep 0.5
    done
    if ! grep -q 'Uvicorn running on' "$LEGACY_SERVER_LOG"; then
      echo "Timed out waiting for the legacy FastMCP server. See $LEGACY_SERVER_LOG" >&2
      exit 1
    fi
  fi

  if ! is_service_ready modern_inspector "$modern_inspector_pid" "$MODERN_INSPECTOR_PORT"; then
    modern_launcher_pid="$(read_pid "$INSPECTOR_LAUNCHER_PID_FILE")"
    if is_managed_process modern_inspector "$modern_launcher_pid"; then
      kill_tree "$modern_launcher_pid"
    fi
    if [[ "$modern_inspector_pid" != "$modern_launcher_pid" ]] && \
        is_managed_process modern_inspector "$modern_inspector_pid"; then
      kill_tree "$modern_inspector_pid"
    fi
    : > "$INSPECTOR_LOG"
    PATH="$NODE_HOME/bin:$PATH" MCP_AUTO_OPEN_ENABLED=false nohup "$NODE_HOME/bin/npx" -y \
      @modelcontextprotocol/inspector@latest --web \
      --config "$ROOT_DIR/inspector-modern.json" >> "$INSPECTOR_LOG" 2>&1 < /dev/null &
    modern_launcher_pid=$!
    echo "$modern_launcher_pid" > "$INSPECTOR_LAUNCHER_PID_FILE"
    echo "Starting Inspector Web in Modern mode..."

    for attempt in $(seq 1 120); do
      if ! is_running "$modern_launcher_pid"; then
        echo "Inspector Web failed to start. See $INSPECTOR_LOG" >&2
        tail -60 "$INSPECTOR_LOG" >&2
        exit 1
      fi
      modern_inspector_url="$(read_inspector_url "$INSPECTOR_LOG" "$MODERN_INSPECTOR_PORT")"
      if [[ -n "$modern_inspector_url" ]] && [[ -n "$(port_pids "$MODERN_INSPECTOR_PORT")" ]]; then
        break
      fi
      sleep 0.5
    done
    modern_inspector_pid="$(port_pids "$MODERN_INSPECTOR_PORT" | head -1)"
    if [[ -z "$modern_inspector_url" || -z "$modern_inspector_pid" ]]; then
      echo "Timed out waiting for Inspector Web. See $INSPECTOR_LOG" >&2
      tail -60 "$INSPECTOR_LOG" >&2
      exit 1
    fi
    echo "$modern_inspector_pid" > "$INSPECTOR_WEB_PID_FILE"
    printf '%s\n' "$modern_inspector_url" > "$INSPECTOR_URL_FILE"
    chmod 600 "$INSPECTOR_LOG" "$INSPECTOR_URL_FILE"
    open "$modern_inspector_url"
    echo "Modern Inspector URL: $modern_inspector_url"
  fi

  if ! is_service_ready legacy_inspector "$legacy_inspector_pid" "$LEGACY_INSPECTOR_PORT"; then
    legacy_launcher_pid="$(read_pid "$LEGACY_INSPECTOR_LAUNCHER_PID_FILE")"
    if is_managed_process legacy_inspector "$legacy_launcher_pid"; then
      kill_tree "$legacy_launcher_pid"
    fi
    if [[ "$legacy_inspector_pid" != "$legacy_launcher_pid" ]] && \
        is_managed_process legacy_inspector "$legacy_inspector_pid"; then
      kill_tree "$legacy_inspector_pid"
    fi
    : > "$LEGACY_INSPECTOR_LOG"
    CLIENT_PORT="$LEGACY_INSPECTOR_PORT" \
      MCP_SANDBOX_PORT="$LEGACY_INSPECTOR_SANDBOX_PORT" \
      MCP_APP_ORIGIN_PORT=0 \
      PATH="$NODE_HOME/bin:$PATH" MCP_AUTO_OPEN_ENABLED=false nohup "$NODE_HOME/bin/npx" -y \
        @modelcontextprotocol/inspector@latest --web \
        --config "$ROOT_DIR/inspector-legacy.json" >> "$LEGACY_INSPECTOR_LOG" 2>&1 < /dev/null &
    legacy_launcher_pid=$!
    echo "$legacy_launcher_pid" > "$LEGACY_INSPECTOR_LAUNCHER_PID_FILE"
    echo "Starting Inspector Web on port $LEGACY_INSPECTOR_PORT in Legacy mode..."

    legacy_inspector_url=""
    for attempt in $(seq 1 120); do
      if ! is_running "$legacy_launcher_pid"; then
        echo "Legacy Inspector Web failed to start. See $LEGACY_INSPECTOR_LOG" >&2
        tail -60 "$LEGACY_INSPECTOR_LOG" >&2
        exit 1
      fi
      legacy_inspector_url="$(read_inspector_url "$LEGACY_INSPECTOR_LOG" "$LEGACY_INSPECTOR_PORT")"
      if [[ -n "$legacy_inspector_url" ]] && [[ -n "$(port_pids "$LEGACY_INSPECTOR_PORT")" ]]; then
        break
      fi
      sleep 0.5
    done
    legacy_inspector_pid="$(port_pids "$LEGACY_INSPECTOR_PORT" | head -1)"
    if [[ -z "$legacy_inspector_url" || -z "$legacy_inspector_pid" ]]; then
      echo "Timed out waiting for Legacy Inspector Web. See $LEGACY_INSPECTOR_LOG" >&2
      tail -60 "$LEGACY_INSPECTOR_LOG" >&2
      exit 1
    fi
    echo "$legacy_inspector_pid" > "$LEGACY_INSPECTOR_WEB_PID_FILE"
    printf '%s\n' "$legacy_inspector_url" > "$LEGACY_INSPECTOR_URL_FILE"
    chmod 600 "$LEGACY_INSPECTOR_LOG" "$LEGACY_INSPECTOR_URL_FILE"
    open "$legacy_inspector_url"
    echo "Legacy Inspector URL: $legacy_inspector_url"
  fi

  if ! is_stdio_inspector_ready "$stdio_inspector_pid"; then
    stdio_launcher_pid="$(read_pid "$STDIO_INSPECTOR_LAUNCHER_PID_FILE")"
    if is_managed_process stdio_inspector "$stdio_launcher_pid"; then
      kill_tree "$stdio_launcher_pid"
    fi
    if [[ "$stdio_inspector_pid" != "$stdio_launcher_pid" ]] && \
        is_managed_process stdio_inspector "$stdio_inspector_pid"; then
      kill_tree "$stdio_inspector_pid"
    fi
    write_stdio_inspector_config
    : > "$STDIO_INSPECTOR_LOG"
    (
      cd "$ROOT_DIR"
      CLIENT_PORT="$STDIO_INSPECTOR_PORT" \
        MCP_SANDBOX_PORT="$STDIO_INSPECTOR_SANDBOX_PORT" \
        MCP_APP_ORIGIN_PORT="$STDIO_INSPECTOR_APP_ORIGIN_PORT" \
        PATH="$NODE_HOME/bin:$PATH" MCP_AUTO_OPEN_ENABLED=false nohup "$NODE_HOME/bin/npx" -y \
          @modelcontextprotocol/inspector@latest --web \
          --config "$STDIO_INSPECTOR_CONFIG" >> "$STDIO_INSPECTOR_LOG" 2>&1 < /dev/null &
      echo "$!" > "$STDIO_INSPECTOR_LAUNCHER_PID_FILE"
    )
    stdio_launcher_pid="$(read_pid "$STDIO_INSPECTOR_LAUNCHER_PID_FILE")"
    echo "$stdio_launcher_pid" > "$STDIO_INSPECTOR_LAUNCHER_PID_FILE"
    echo "Starting the independent stdio MCP Inspector Web..."

    stdio_inspector_url=""
    for attempt in $(seq 1 120); do
      if ! is_running "$stdio_launcher_pid"; then
        echo "stdio Inspector Web failed to start. See $STDIO_INSPECTOR_LOG" >&2
        tail -60 "$STDIO_INSPECTOR_LOG" >&2
        exit 1
      fi
      stdio_inspector_url="$(read_inspector_url "$STDIO_INSPECTOR_LOG" "$STDIO_INSPECTOR_PORT")"
      if [[ -n "$stdio_inspector_url" ]] && \
          [[ -n "$(port_pids "$STDIO_INSPECTOR_PORT")" ]] && \
          [[ -n "$(port_pids "$STDIO_INSPECTOR_SANDBOX_PORT")" ]] && \
          [[ -n "$(port_pids "$STDIO_INSPECTOR_APP_ORIGIN_PORT")" ]]; then
        break
      fi
      sleep 0.5
    done
    stdio_inspector_pid="$(port_pids "$STDIO_INSPECTOR_PORT" | head -1)"
    if [[ -z "$stdio_inspector_url" || -z "$stdio_inspector_pid" ]] || \
        [[ -z "$(port_pids "$STDIO_INSPECTOR_SANDBOX_PORT")" ]] || \
        [[ -z "$(port_pids "$STDIO_INSPECTOR_APP_ORIGIN_PORT")" ]]; then
      echo "Timed out waiting for the stdio Inspector Web. See $STDIO_INSPECTOR_LOG" >&2
      tail -60 "$STDIO_INSPECTOR_LOG" >&2
      exit 1
    fi
    echo "$stdio_inspector_pid" > "$STDIO_INSPECTOR_WEB_PID_FILE"
    printf '%s\n' "$stdio_inspector_url" > "$STDIO_INSPECTOR_URL_FILE"
    chmod 600 "$STDIO_INSPECTOR_LOG" "$STDIO_INSPECTOR_URL_FILE"
    open "$stdio_inspector_url"
    echo "stdio Inspector URL: $stdio_inspector_url"
  fi

  show_status
}

test_services() {
  local server_pid
  local legacy_server_pid
  server_pid="$(read_pid "$SERVER_PID_FILE")"
  legacy_server_pid="$(read_pid "$LEGACY_SERVER_PID_FILE")"
  if ! is_service_ready server "$server_pid" "$MODERN_PORT"; then
    echo "Modern MCP server is not running. Start it with: $0 start" >&2
    exit 1
  fi
  if ! is_service_ready legacy "$legacy_server_pid" "$LEGACY_PORT"; then
    echo "Legacy FastMCP server is not running. Start it with: $0 start" >&2
    exit 1
  fi
  "$MODERN_PYTHON" "$SMOKE_TEST_SCRIPT"
}

case "${1:-}" in
  start) start_services ;;
  stop) stop_services ;;
  status) show_status ;;
  test) test_services ;;
  *) usage; exit 2 ;;
esac
