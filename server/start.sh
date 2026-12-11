#!/usr/bin/env bash
set -Eeuo pipefail

# This launcher downloads a Java 22 runtime beside itself on first use.
SERVER_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
JAR_NAME="deepright-1.0.jar"
SCRIPT_PATH="$SERVER_DIR/start.sh"
if [[ -f "$SERVER_DIR/$JAR_NAME" ]]; then
  JAR_PATH="$SERVER_DIR/$JAR_NAME"
else
  JAR_PATH="$SERVER_DIR/target/$JAR_NAME"
fi
JAVA_RUNTIME_DIR="$SERVER_DIR/java-runtime"
JAVA_PATH="$JAVA_RUNTIME_DIR/bin/java"
DOWNLOAD_LOCK_DIR=""
DOWNLOAD_TMP_DIR=""

case "$(uname -s)" in
  Darwin) RUNTIME_OS="mac" ;;
  Linux) RUNTIME_OS="linux" ;;
  MINGW*|MSYS*|CYGWIN*)
    echo "请在 Windows 上运行同目录的 start.bat。" >&2
    exit 1
    ;;
  *)
    echo "不支持的操作系统: $(uname -s)" >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) RUNTIME_ARCH="x64" ;;
  aarch64|arm64) RUNTIME_ARCH="aarch64" ;;
  *)
    echo "不支持的处理器架构: $(uname -m)" >&2
    exit 1
    ;;
esac

# Desktop apps started by launchd do not inherit variables defined only in an
# interactive shell's rc file. Read the supported Vertex settings from the
# user's configured interactive shell when they are missing here.
vertex_environment_is_set() {
  [[ -n "${VERTEX_TOKEN_EXCHANGE_APP_ID:-}" || \
    -n "${VERTEX_TOKEN_EXCHANGE_REMOTE:-}" || \
    -n "${VERTEX_PROJECT_ID:-}" || \
    -n "${VERTEX_TOKEN_URI:-}" || \
    -n "${VERTEX_TOKEN_KEY:-}" ]]
}

load_vertex_environment_from_user_shell() {
  local login_shell="${SHELL:-}"
  local shell_name shell_code key value entry pending_key="" marker_found=0
  local marker="__DEEPRIGHT_VERTEX_ENV_BEGIN__"

  if [[ -n "${VERTEX_TOKEN_EXCHANGE_APP_ID:-}" && \
    -n "${VERTEX_TOKEN_EXCHANGE_REMOTE:-}" && \
    -n "${VERTEX_PROJECT_ID:-}" && \
    -n "${VERTEX_TOKEN_URI:-}" && \
    -n "${VERTEX_TOKEN_KEY:-}" ]]; then
    return 0
  fi

  if [[ -z "$login_shell" ]]; then
    if [[ "$RUNTIME_OS" == "mac" ]]; then
      login_shell="/bin/zsh"
    else
      login_shell="/bin/bash"
    fi
  fi
  [[ -x "$login_shell" ]] || return 0

  shell_name="${login_shell##*/}"
  case "$shell_name" in
    zsh)
      shell_code='unsetopt nounset 2>/dev/null || true; printf "\0__DEEPRIGHT_VERTEX_ENV_BEGIN__\0"; for key in VERTEX_TOKEN_EXCHANGE_APP_ID VERTEX_TOKEN_EXCHANGE_REMOTE VERTEX_PROJECT_ID VERTEX_TOKEN_URI VERTEX_TOKEN_KEY; do value="${(P)key}"; printf "%s\0%s\0" "$key" "$value"; done'
      ;;
    bash)
      shell_code='set +u; printf "\0__DEEPRIGHT_VERTEX_ENV_BEGIN__\0"; for key in VERTEX_TOKEN_EXCHANGE_APP_ID VERTEX_TOKEN_EXCHANGE_REMOTE VERTEX_PROJECT_ID VERTEX_TOKEN_URI VERTEX_TOKEN_KEY; do value="${!key}"; printf "%s\0%s\0" "$key" "$value"; done'
      ;;
    *)
      return 0
      ;;
  esac

  while IFS= read -r -d '' entry; do
    if (( ! marker_found )); then
      if [[ "$entry" == "$marker" ]]; then
        marker_found=1
      fi
      continue
    fi

    if [[ -z "$pending_key" ]]; then
      pending_key="$entry"
      continue
    fi

    key="$pending_key"
    value="$entry"
    pending_key=""
    case "$key" in
      VERTEX_TOKEN_EXCHANGE_APP_ID)
        if [[ -z "${VERTEX_TOKEN_EXCHANGE_APP_ID:-}" && -n "$value" ]]; then export "VERTEX_TOKEN_EXCHANGE_APP_ID=$value"; fi
        ;;
      VERTEX_TOKEN_EXCHANGE_REMOTE)
        if [[ -z "${VERTEX_TOKEN_EXCHANGE_REMOTE:-}" && -n "$value" ]]; then export "VERTEX_TOKEN_EXCHANGE_REMOTE=$value"; fi
        ;;
      VERTEX_PROJECT_ID)
        if [[ -z "${VERTEX_PROJECT_ID:-}" && -n "$value" ]]; then export "VERTEX_PROJECT_ID=$value"; fi
        ;;
      VERTEX_TOKEN_URI)
        if [[ -z "${VERTEX_TOKEN_URI:-}" && -n "$value" ]]; then export "VERTEX_TOKEN_URI=$value"; fi
        ;;
      VERTEX_TOKEN_KEY)
        if [[ -z "${VERTEX_TOKEN_KEY:-}" && -n "$value" ]]; then export "VERTEX_TOKEN_KEY=$value"; fi
        ;;
    esac
  done < <("$login_shell" -ic "$shell_code" 2>/dev/null)
}

load_vertex_environment_from_user_shell
if vertex_environment_is_set; then
  export VERTEX_ENABLE=true
fi
VERTEX_ENABLED=false
case "${VERTEX_ENABLE:-}" in
  [Tt][Rr][Uu][Ee]|1|[Yy][Ee][Ss]|[Oo][Nn])
    VERTEX_ENABLE=true
    export VERTEX_ENABLE
    VERTEX_ENABLED=true
    ;;
esac
echo "Vertex token exchange: VERTEX_ENABLE=$VERTEX_ENABLED"

case "$RUNTIME_OS/$RUNTIME_ARCH" in
  mac/x64)
    OFFICIAL_FILE="OpenJDK22U-jre_x64_mac_hotspot_22.0.2_9.tar.gz"
    OFFICIAL_SHA256="ab0fe9b4cd5c38ea1ceb1c675b1722d510038f657f79ce97a811b3d13d3882a6"
    MIRROR_SHA256="ae31fe10916429e3fe284266095067a5ce9fecbdc03ff1a079d20459f731ca36"
    MIRROR_PLATFORM="macos-x64"
    ;;
  mac/aarch64)
    OFFICIAL_FILE="OpenJDK22U-jre_aarch64_mac_hotspot_22.0.2_9.tar.gz"
    OFFICIAL_SHA256="d1b72dcf7a5d18b9b394acb7a64667eb089a82c8112214fb5d1e5a24a4b09202"
    MIRROR_SHA256="d10f82429d01047968c52c7975c326388cb5d212791e14c1de21c987463a4b53"
    MIRROR_PLATFORM="macos-aarch64"
    ;;
  linux/x64)
    OFFICIAL_FILE="OpenJDK22U-jre_x64_linux_hotspot_22.0.2_9.tar.gz"
    OFFICIAL_SHA256="41e401f287e1850631b259b483929462217ac6b1cc3c7359d80b1cc01ee5a666"
    MIRROR_SHA256="4d65cc6ed28711768fd72c2043a7925f7c83f5f51bb64970bd9d52f7791fc6ac"
    MIRROR_PLATFORM="linux-x64"
    ;;
  linux/aarch64)
    OFFICIAL_FILE="OpenJDK22U-jre_aarch64_linux_hotspot_22.0.2_9.tar.gz"
    OFFICIAL_SHA256="7cf494b51625505d1843ad032677d885bd8000a80d0d38396685f25acbdb5708"
    MIRROR_SHA256="b272e3228d2a3e04b126d54844d33cc6d137256490526cd08679d7023d07d4b7"
    MIRROR_PLATFORM="linux-aarch64"
    ;;
  *)
    echo "暂不支持下载 $RUNTIME_OS/$RUNTIME_ARCH 的 Java 22 运行时。" >&2
    exit 1
    ;;
esac

OFFICIAL_URL="https://github.com/adoptium/temurin22-binaries/releases/download/jdk-22.0.2%2B9/$OFFICIAL_FILE"
MIRROR_URL="https://repo.huaweicloud.com/openjdk/22/openjdk-22_${MIRROR_PLATFORM}_bin.tar.gz"

DEFAULT_JVM_OPTS="-Xms3g -Xmx3g -XX:+UseG1GC"
JVM_OPTS="${JVM_OPTS:-$DEFAULT_JVM_OPTS}"
read -r -a JVM_ARGS <<< "$JVM_OPTS"

prepare_vertex_runtime_config() {
  [[ "$VERTEX_ENABLED" == "true" ]] || return 0

  local existing_config_path="${CONFIG_PATH:-}"
  local option config_file source_config vertex_config_dir right_global_config rewritten_config
  local -a filtered_jvm_args=()

  for option in "${JVM_ARGS[@]}"; do
    case "$option" in
      -Dconfig.path=*) existing_config_path="${option#*=}" ;;
      -Dconfig.path) existing_config_path="" ;;
      *) filtered_jvm_args+=("$option") ;;
    esac
  done
  JVM_ARGS=("${filtered_jvm_args[@]}")

  if [[ -n "$existing_config_path" && "$existing_config_path" != /* ]]; then
    existing_config_path="$SERVER_DIR/$existing_config_path"
  fi

  vertex_config_dir="$SERVER_DIR/.deepright-vertex-config"
  if ! mkdir -p "$vertex_config_dir" || ! chmod 700 "$vertex_config_dir"; then
    echo "错误: 无法创建 Vertex 配置覆盖目录: $vertex_config_dir" >&2
    return 1
  fi

  if [[ "$existing_config_path" != "$vertex_config_dir" ]]; then
    for config_file in application.properties right-global.properties right-thread.properties; do
      rm -f "$vertex_config_dir/$config_file"
      source_config="$existing_config_path/$config_file"
      if [[ -n "$existing_config_path" && -f "$source_config" ]]; then
        if ! cp "$source_config" "$vertex_config_dir/$config_file" || ! chmod 600 "$vertex_config_dir/$config_file"; then
          echo "错误: 无法复制外部配置文件: $source_config" >&2
          return 1
        fi
      fi
    done
  fi

  right_global_config="$vertex_config_dir/right-global.properties"
  if ! touch "$right_global_config" || ! chmod 600 "$right_global_config"; then
    echo "错误: 无法创建 Vertex 开关配置: $right_global_config" >&2
    return 1
  fi

  # Replace any existing value instead of appending duplicates on every start.
  # The custom PropertyProcessor gives this external file higher priority than
  # the JAR's right-global.properties, so the final value controls the feature.
  if ! rewritten_config="$(mktemp "$vertex_config_dir/.right-global.properties.XXXXXX")"; then
    echo "错误: 无法创建 Vertex 开关配置临时文件: $vertex_config_dir" >&2
    return 1
  fi
  if ! awk '
    {
      property = $0
      sub(/^[[:space:]]+/, "", property)
      if (property ~ /^[#!]/) {
        print
        next
      }
      if (property ~ /^vertex[.]enable([[:space:]]*[:=]|[[:space:]]|$)/) {
        next
      }
      print
    }
    END { print "vertex.enable=true" }
  ' "$right_global_config" > "$rewritten_config" || ! chmod 600 "$rewritten_config" || ! mv -f "$rewritten_config" "$right_global_config"; then
    rm -f -- "$rewritten_config"
    echo "错误: 无法写入 Vertex 开关配置: $right_global_config" >&2
    return 1
  fi

  JVM_ARGS+=("-Dconfig.path=$vertex_config_dir")
  echo "Vertex token exchange: 已通过本次启动配置设置 vertex.enable=true"
  return 0
}

if [[ ! -f "$JAR_PATH" ]]; then
  echo "错误: 找不到 JAR: $JAR_PATH" >&2
  exit 1
fi

java_22_is_usable() {
  local java_executable="$1"
  local version_output
  [[ -x "$java_executable" ]] || return 1
  version_output="$("$java_executable" -version 2>&1)" || return 1
  grep -Eq 'version "22([.]|")' <<< "$version_output"
}

runtime_is_usable() {
  local runtime_dir="$1"
  local relative_path
  [[ -f "$runtime_dir/lib/modules" && -f "$runtime_dir/release" ]] || return 1
  [[ -s "$runtime_dir/.deepright-runtime-files" ]] || return 1
  while IFS= read -r relative_path; do
    [[ -e "$runtime_dir/$relative_path" ]] || return 1
  done < "$runtime_dir/.deepright-runtime-files"
  java_22_is_usable "$runtime_dir/bin/java"
}

process_start_epoch() {
  local process_id="$1"
  local elapsed started
  if [[ "$RUNTIME_OS" == "linux" ]]; then
    elapsed="$(ps -p "$process_id" -o etimes= 2>/dev/null | tr -d '[:space:]')"
    [[ "$elapsed" =~ ^[0-9]+$ ]] || return 1
    printf '%s\n' "$(( $(date +%s) - 10#$elapsed ))"
    return 0
  fi

  started="$(ps -p "$process_id" -o lstart= 2>/dev/null | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')"
  [[ -n "$started" ]] || return 1
  date -j -f "%a %b %e %T %Y" "$started" +%s 2>/dev/null
}

runtime_lock_directory_mtime() {
  if [[ "$RUNTIME_OS" == "linux" ]]; then
    stat -c '%Y' "$1" 2>/dev/null
  else
    stat -f '%m' "$1" 2>/dev/null
  fi
}

legacy_runtime_lock_owner_is_active() {
  local lock_mtime current_time lock_age process_list process_id process_command process_started
  lock_mtime="$(runtime_lock_directory_mtime "$DOWNLOAD_LOCK_DIR")" || return 0
  [[ "$lock_mtime" =~ ^[0-9]+$ ]] || return 0
  current_time="$(date +%s)"
  lock_age=$((current_time - lock_mtime))
  if (( lock_age < 5 )); then
    # A new launcher may not have published its owner file yet.
    return 0
  fi

  process_list="$(ps -A -o pid= -o command= 2>/dev/null || ps -ax -o pid= -o command= 2>/dev/null || true)"
  while read -r process_id process_command; do
    [[ "$process_id" =~ ^[0-9]+$ ]] || continue
    [[ "$process_id" == "$$" ]] && continue
    case "$process_command" in
      *"$SCRIPT_PATH"*) ;;
      *) continue ;;
    esac
    process_started="$(process_start_epoch "$process_id" 2>/dev/null || true)"
    [[ "$process_started" =~ ^[0-9]+$ ]] || continue
    if (( process_started <= lock_mtime + 2 )); then
      return 0
    fi
  done <<< "$process_list"
  return 1
}

runtime_download_lock_owner_is_active() {
  local owner_file owner_pid owner_started owner_script process_started process_command difference
  owner_file="$DOWNLOAD_LOCK_DIR/owner"
  if [[ ! -f "$owner_file" ]]; then
    legacy_runtime_lock_owner_is_active
    return $?
  fi

  owner_pid="$(sed -n '1p' "$owner_file" 2>/dev/null || true)"
  owner_started="$(sed -n '2p' "$owner_file" 2>/dev/null || true)"
  owner_script="$(sed -n '3p' "$owner_file" 2>/dev/null || true)"
  if [[ ! "$owner_pid" =~ ^[0-9]+$ ]] || ! kill -0 "$owner_pid" 2>/dev/null; then
    return 1
  fi
  process_command="$(ps -ww -p "$owner_pid" -o command= 2>/dev/null || true)"
  case "$process_command" in
    *"$SCRIPT_PATH"*) ;;
    *) return 1 ;;
  esac
  [[ "$owner_script" == "$SCRIPT_PATH" ]] || return 1

  process_started="$(process_start_epoch "$owner_pid" 2>/dev/null || true)"
  if [[ "$owner_started" =~ ^[0-9]+$ && "$process_started" =~ ^[0-9]+$ ]]; then
    difference=$((process_started - owner_started))
    (( difference < 0 )) && difference=$((-difference))
    (( difference <= 2 ))
    return $?
  fi
  # If process start time is unavailable, a live process with the matching
  # script path is safer to wait for than to replace underneath.
  return 0
}

reclaim_stale_runtime_lock() {
  local stale_lock_dir
  stale_lock_dir="$DOWNLOAD_LOCK_DIR.stale.$$.$RANDOM"
  if ! mv "$DOWNLOAD_LOCK_DIR" "$stale_lock_dir" 2>/dev/null; then
    return 1
  fi
  if ! rm -rf -- "$stale_lock_dir"; then
    echo "错误: 无法清理上次中断留下的 Java 下载锁。" >&2
    return 1
  fi
  return 0
}

cleanup_stale_runtime_temps() {
  local stale_dir
  for stale_dir in "$SERVER_DIR"/.java-runtime.tmp.*; do
    [[ -d "$stale_dir" && ! -L "$stale_dir" ]] || continue
    if ! rm -rf -- "$stale_dir"; then
      echo "错误: 无法清理上次中断留下的 Java 临时目录: $stale_dir" >&2
      return 1
    fi
  done
}

sha256_file() {
  local file_path="$1"
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$file_path" | awk '{print tolower($1)}'
  elif command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file_path" | awk '{print tolower($1)}'
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$file_path" | awk '{print tolower($NF)}'
  else
    echo "错误: 需要 shasum、sha256sum 或 openssl 来校验下载文件。" >&2
    return 1
  fi
}

download_file() {
  local url="$1"
  local destination="$2"
  if command -v curl >/dev/null 2>&1; then
    curl --fail --location --retry 2 --retry-max-time 300 --connect-timeout 20 --max-time 300 --progress-bar "$url" --output "$destination"
  elif command -v wget >/dev/null 2>&1; then
    wget --tries=1 --timeout=300 --show-progress --progress=bar:force:noscroll --output-document="$destination" "$url"
  else
    echo "错误: 需要 curl 或 wget 才能下载 Java 运行时。" >&2
    return 1
  fi
}

download_and_verify() {
  local label="$1"
  local url="$2"
  local expected_sha256="$3"
  local destination="$4"
  local actual_sha256

  echo "正在从${label}下载 Java 22 运行时，下载进度如下："
  rm -f -- "$destination"
  if ! download_file "$url" "$destination"; then
    rm -f -- "$destination"
    echo "${label}下载失败。" >&2
    return 1
  fi
  actual_sha256="$(sha256_file "$destination")"
  if [[ "$actual_sha256" != "$expected_sha256" ]]; then
    rm -f -- "$destination"
    echo "${label}文件校验失败，已丢弃下载文件。" >&2
    return 1
  fi
  echo "${label}下载完成，SHA-256 校验通过。"
}

cleanup_runtime_download() {
  if [[ -n "$DOWNLOAD_TMP_DIR" ]]; then
    rm -rf -- "$DOWNLOAD_TMP_DIR"
    DOWNLOAD_TMP_DIR=""
  fi
  if [[ -n "$DOWNLOAD_LOCK_DIR" && -f "$DOWNLOAD_LOCK_DIR/owner" ]]; then
    local owner_pid
    owner_pid="$(sed -n '1p' "$DOWNLOAD_LOCK_DIR/owner" 2>/dev/null || true)"
    if [[ "$owner_pid" == "$$" ]]; then
      rm -f -- "$DOWNLOAD_LOCK_DIR/owner"
      rmdir "$DOWNLOAD_LOCK_DIR" 2>/dev/null || true
      DOWNLOAD_LOCK_DIR=""
    fi
  elif [[ -n "$DOWNLOAD_LOCK_DIR" ]]; then
    rmdir "$DOWNLOAD_LOCK_DIR" 2>/dev/null || true
    DOWNLOAD_LOCK_DIR=""
  fi
}

ensure_runtime() {
  local wait_count=0 owner_started owner_tmp
  local archive_path extract_dir extracted_java extracted_root staged_runtime old_runtime
  local runtime_source

  if runtime_is_usable "$JAVA_RUNTIME_DIR"; then
    echo "已发现可用的 Java 22 运行时，将复用本地版本。"
    return 0
  fi

  DOWNLOAD_LOCK_DIR="$SERVER_DIR/.java-runtime-download.lock"
  while ! mkdir "$DOWNLOAD_LOCK_DIR" 2>/dev/null; do
    if [[ ! -d "$DOWNLOAD_LOCK_DIR" ]]; then
      echo "错误: 无法在 $SERVER_DIR 创建 Java 运行时下载锁。" >&2
      DOWNLOAD_LOCK_DIR=""
      return 1
    fi
    if runtime_is_usable "$JAVA_RUNTIME_DIR"; then
      echo "Java 运行时已由另一个进程准备完成。"
      DOWNLOAD_LOCK_DIR=""
      return 0
    fi
    if ! runtime_download_lock_owner_is_active; then
      echo "检测到上次 Java 运行时准备中断，正在自动清理并重试..."
      if reclaim_stale_runtime_lock; then
        wait_count=0
        continue
      fi
    fi
    if (( wait_count >= 300 )); then
      echo "错误: 等待其他进程准备 Java 运行时超过 10 分钟，请再次启动以自动恢复。" >&2
      DOWNLOAD_LOCK_DIR=""
      return 1
    fi
    if (( wait_count == 0 )); then
      echo "检测到另一个进程正在准备 Java 运行时，等待其完成..."
    fi
    sleep 2
    ((wait_count += 1))
  done

  owner_started="$(process_start_epoch "$$" 2>/dev/null || true)"
  owner_tmp="$DOWNLOAD_LOCK_DIR/owner.tmp.$$"
  if ! {
    printf '%s\n' "$$"
    printf '%s\n' "$owner_started"
    printf '%s\n' "$SCRIPT_PATH"
  } > "$owner_tmp" || ! mv "$owner_tmp" "$DOWNLOAD_LOCK_DIR/owner"; then
    rm -f -- "$owner_tmp"
    rmdir "$DOWNLOAD_LOCK_DIR" 2>/dev/null || true
    DOWNLOAD_LOCK_DIR=""
    echo "错误: 无法记录 Java 运行时准备进程。" >&2
    return 1
  fi
  trap cleanup_runtime_download EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  if ! cleanup_stale_runtime_temps; then
    return 1
  fi
  if runtime_is_usable "$JAVA_RUNTIME_DIR"; then
    echo "Java 运行时已由另一个进程准备完成。"
    return 0
  fi
  if ! DOWNLOAD_TMP_DIR="$(mktemp -d "$SERVER_DIR/.java-runtime.tmp.XXXXXX")"; then
    echo "错误: 无法在 $SERVER_DIR 创建 Java 运行时下载临时目录。" >&2
    return 1
  fi
  archive_path="$DOWNLOAD_TMP_DIR/runtime.tar.gz"
  extract_dir="$DOWNLOAD_TMP_DIR/extracted"
  staged_runtime="$DOWNLOAD_TMP_DIR/java-runtime"
  mkdir -p "$extract_dir"

  if [[ "$RUNTIME_OS" == "linux" ]]; then
    if download_and_verify "华为云 OpenJDK 22 镜像源" "$MIRROR_URL" "$MIRROR_SHA256" "$archive_path"; then
      runtime_source="mirror"
    else
      echo "华为云镜像不可用，切换到 Adoptium 官方源..."
      if ! download_and_verify "Adoptium 官方源" "$OFFICIAL_URL" "$OFFICIAL_SHA256" "$archive_path"; then
        echo "错误: Java 22 运行时下载失败，请稍后重试。" >&2
        return 1
      fi
      runtime_source="official"
    fi
  elif download_and_verify "Adoptium 官方源" "$OFFICIAL_URL" "$OFFICIAL_SHA256" "$archive_path"; then
    runtime_source="official"
  else
    echo "切换到华为云 OpenJDK 22 镜像源..."
    if ! download_and_verify "华为云镜像源" "$MIRROR_URL" "$MIRROR_SHA256" "$archive_path"; then
      echo "错误: Java 22 运行时下载失败，请稍后重试。" >&2
      return 1
    fi
    runtime_source="mirror"
  fi

  echo "正在解压 Java 运行时..."
  if ! tar -xzf "$archive_path" -C "$extract_dir"; then
    echo "错误: Java 运行时解压失败。" >&2
    return 1
  fi
  extracted_java="$(find "$extract_dir" \( -type f -o -type l \) -path '*/bin/java' -print -quit)"
  if [[ -z "$extracted_java" ]]; then
    echo "错误: 下载包中未找到 bin/java。" >&2
    return 1
  fi
  extracted_root="${extracted_java%/bin/java}"

  if [[ "$runtime_source" == "mirror" ]]; then
    # The mirror carries a JDK archive. Use jlink to keep only the runtime modules
    # commonly needed by server applications, instead of retaining compiler tools.
    if [[ ! -x "$extracted_root/bin/jlink" ]]; then
      echo "错误: 镜像归档中没有可用的 jlink，无法生成精简运行时。" >&2
      return 1
    fi
    echo "镜像提供的是 JDK 归档，正在用 jlink 生成精简运行时..."
    "$extracted_root/bin/jlink" \
      --add-modules java.se,jdk.unsupported,jdk.crypto.ec,jdk.localedata,jdk.charsets,jdk.zipfs,jdk.security.auth,jdk.naming.dns,jdk.management \
      --strip-debug --no-man-pages --no-header-files --compress=2 \
      --output "$staged_runtime"
  else
    mkdir -p "$staged_runtime"
    cp -R "$extracted_root/." "$staged_runtime/"
  fi

  chmod +x "$staged_runtime/bin/java"
  (
    cd -- "$staged_runtime"
    find . \( -type f -o -type l \) ! -path './.deepright-runtime-files' -print \
      | sed 's#^\./##' \
      | LC_ALL=C sort
  ) > "$DOWNLOAD_TMP_DIR/runtime-files.manifest"
  cp "$DOWNLOAD_TMP_DIR/runtime-files.manifest" "$staged_runtime/.deepright-runtime-files"
  if ! runtime_is_usable "$staged_runtime"; then
    echo "错误: Java 运行时解压不完整或无法运行，未安装到 server 目录。" >&2
    return 1
  fi

  old_runtime="$DOWNLOAD_TMP_DIR/old-java-runtime"
  if [[ -e "$JAVA_RUNTIME_DIR" ]]; then
    mv "$JAVA_RUNTIME_DIR" "$old_runtime"
  fi
  if ! mv "$staged_runtime" "$JAVA_RUNTIME_DIR"; then
    [[ -e "$old_runtime" ]] && mv "$old_runtime" "$JAVA_RUNTIME_DIR"
    echo "错误: 无法安装 Java 运行时到 $JAVA_RUNTIME_DIR" >&2
    return 1
  fi
  echo "Java 22 运行时已准备完成。"
}

if ! ensure_runtime; then
  exit 1
fi
JAVA_PATH="$JAVA_RUNTIME_DIR/bin/java"

case "$SERVER_DIR" in
  */Contents/Resources/server|/Volumes/*/server)
    LOG_DIR="${HOME:-$SERVER_DIR}/Library/Logs/DeepRight/server"
    ;;
  *)
    LOG_DIR="$SERVER_DIR/logs"
    ;;
esac
LOG_FILE="$LOG_DIR/deepright-server.log"
export JAVA_HOME="$JAVA_RUNTIME_DIR"
export PATH="$JAVA_HOME/bin:$PATH"
export LOGGING_FILE_NAME="$LOG_DIR/application.log"
export LOGGING_FILE_ERROR="$LOG_DIR/error.log"
cd -- "$SERVER_DIR"

REQUESTED_PORT=""
for argument in "$@"; do
  case "$argument" in
    --chat.http.port=*) REQUESTED_PORT="${argument#*=}" ;;
  esac
done

tcp_port_state() {
  local port="$1"
  local numeric_port
  if [[ ! "$port" =~ ^[0-9]+$ ]]; then
    echo "无效端口"
    return
  fi
  numeric_port=$((10#$port))
  if (( numeric_port < 1 || numeric_port > 65535 )); then
    echo "无效端口"
    return
  fi

  if [[ "$RUNTIME_OS" == "mac" ]]; then
    if ! command -v lsof >/dev/null 2>&1; then
      echo "无法检测（lsof 不可用）"
    elif lsof -nP -iTCP:"$numeric_port" -sTCP:LISTEN -t >/dev/null 2>&1; then
      echo "已被占用"
    else
      echo "可用"
    fi
    return
  fi

  local -a tcp_tables=()
  [[ -r /proc/net/tcp ]] && tcp_tables+=(/proc/net/tcp)
  [[ -r /proc/net/tcp6 ]] && tcp_tables+=(/proc/net/tcp6)
  if (( ${#tcp_tables[@]} == 0 )); then
    echo "无法检测（/proc/net/tcp 不可读）"
    return
  fi
  local hex_port
  hex_port="$(printf '%04X' "$numeric_port")"
  if awk -v port="$hex_port" 'NR > 1 { local_address = $2; sub(/^.*:/, "", local_address); if (toupper(local_address) == port && $4 == "0A") found = 1 } END { exit(found ? 0 : 1) }' "${tcp_tables[@]}"; then
    echo "已被占用"
  else
    echo "可用"
  fi
}

if [[ -n "$REQUESTED_PORT" ]]; then
  RUNNING_PIDS="$(ps -ax -o pid= -o command= | awk -v jar="$JAR_NAME" -v port_arg="--chat.http.port=$REQUESTED_PORT" '$2 ~ /(^|\/)java$/ && index($0, jar) && index($0, port_arg) { print $1 }')"
else
  RUNNING_PIDS="$(ps -ax -o pid= -o command= | awk -v jar="$JAR_NAME" '$2 ~ /(^|\/)java$/ && index($0, jar) { print $1 }')"
fi
if [[ -n "$RUNNING_PIDS" ]]; then
  echo "警告: $JAR_NAME 已经在运行中 (PID: ${RUNNING_PIDS//$'\n'/, })，请先停止它！"
  exit 1
fi

if ! prepare_vertex_runtime_config; then
  exit 1
fi

mkdir -p "$LOG_DIR"
echo "服务目录: $SERVER_DIR"
if [[ -n "${CHAT_HTTP_HOST:-}" ]]; then
  echo "服务地址主机: $CHAT_HTTP_HOST"
else
  echo "服务地址主机: 未通过环境变量指定（使用服务端配置文件默认值）"
fi
EFFECTIVE_HTTP_PORT="${REQUESTED_PORT:-${CHAT_HTTP_PORT:-}}"
if [[ -n "$EFFECTIVE_HTTP_PORT" ]]; then
  echo "服务端口: $EFFECTIVE_HTTP_PORT（$(tcp_port_state "$EFFECTIVE_HTTP_PORT")）"
else
  echo "服务端口: 未通过环境变量或启动参数指定（使用服务端配置文件默认值，未检测端口状态）"
fi
if [[ -n "${REDIS_DATA_PORT:-}" ]]; then
  echo "Redis 数据端口: $REDIS_DATA_PORT（$(tcp_port_state "$REDIS_DATA_PORT")）"
else
  echo "Redis 数据端口: 未通过环境变量指定（使用服务端配置文件默认值，未检测端口状态）"
fi
if [[ -n "${REDIS_EVENT_PORT:-}" ]]; then
  echo "Redis 事件端口: $REDIS_EVENT_PORT（$(tcp_port_state "$REDIS_EVENT_PORT")）"
else
  echo "Redis 事件端口: 未通过环境变量指定（使用服务端配置文件默认值，未检测端口状态）"
fi
echo "Java 运行时路径: $JAVA_PATH"
JAVA_VERSION="$("$JAVA_PATH" -version 2>&1 | head -n 1)"
echo "Java 版本: $JAVA_VERSION"
echo "正在启动 ${JAR_NAME}，JVM 参数: $JVM_OPTS"
nohup "$JAVA_PATH" "${JVM_ARGS[@]}" -jar "$JAR_PATH" "$@" >> "$LOG_FILE" 2>&1 < /dev/null &
NEW_PID=$!

sleep 2
if kill -0 "$NEW_PID" 2>/dev/null; then
  echo "启动成功！PID 进程号为: $NEW_PID"
  echo "日志文件: $LOG_FILE"
else
  echo "启动失败，请检查日志: $LOG_FILE" >&2
  if [[ -f "$LOG_FILE" ]]; then
    tail -n 40 "$LOG_FILE" >&2
  fi
  exit 1
fi
