#!/usr/bin/env bash
set -Eeuo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
runner="$root/deploy/rebuild-restart.sh"
counter="$root/deploy/.lighting-version"
lock="$counter.lock"
input="$root/VERSION.lighting"

if [[ ! -f "$runner" || ! -r "$runner" ]]; then
    echo "找不到可读取的部署脚本 $runner" >&2
    exit 1
fi

# 现场脚本接受重复的 --push。帮助和非法参数仍由原脚本解释，不占版本。
for arg in "$@"; do
    if [[ "$arg" != --push ]]; then
        exec bash "$runner" "$@"
    fi
done

compose="$root/deploy/docker-compose.dev.yml"
if [[ ! -f "$compose" || ! -f "$root/Dockerfile" ]]; then
    echo "缺少 deploy/docker-compose.dev.yml 或 Dockerfile，未分配版本。" >&2
    exit 1
fi
for cmd in docker curl python3 flock; do
    if ! command -v "$cmd" >/dev/null; then
        echo "缺少部署命令 ${cmd}，未分配版本。" >&2
        exit 1
    fi
done
docker compose version >/dev/null

if ! mkdir "$lock"; then
    echo "无法获取打包锁，请检查是否已有构建运行：$lock" >&2
    exit 1
fi
cleanup() {
    rm -f "$lock/next"
    rmdir "$lock"
}
trap cleanup EXIT

if [[ -e "$input" || -L "$input" ]]; then
    echo "构建版本文件已存在，请检查上次打包是否中断：$input" >&2
    exit 1
fi

patch=0
if [[ -e "$counter" || -L "$counter" ]]; then
    if [[ ! -f "$counter" || -L "$counter" ]]; then
        echo "版本记录文件异常：$counter" >&2
        exit 1
    fi
    last=$(cat "$counter")
    if [[ ! "$last" =~ ^1\.0\.(0|[1-9][0-9]{0,17})$ ]] ||
        ! printf '%s\n' "$last" | cmp -s - "$counter"; then
        echo "版本记录损坏，停止打包：$counter" >&2
        exit 1
    fi
    patch=$((BASH_REMATCH[1] + 1))
fi

# 先持久化已分配的版本。即使推送或重启失败，下一次也不会重用该号。
version="1.0.$patch"
printf '%s\n' "$version" > "$lock/next"
mv "$lock/next" "$counter"
(set -C; printf '%s\n' "$version" > "$input")
trap 'rm -f "$input"; cleanup' EXIT
printf 'Lighting %s\n' "$version"
bash "$runner" "$@"

# 现场脚本确认 HTTP 可达后，再验证本次实际运行的容器与对外返回的产品号。
running=$(docker compose -f "$compose" exec -T new-api /new-api --version)
if [[ "$running" != "$version" ]]; then
    echo "运行容器版本与预期 $version 不符，请检查镜像，暂停生产交付。" >&2
    exit 1
fi
for endpoint in version status; do
    if ! curl -fsS --max-time 5 "http://localhost:3300/api/$endpoint" |
        python3 -c 'import json, sys
response = json.load(sys.stdin)
sys.exit(not (response.get("success") is True and response.get("data", {}).get("version") == sys.argv[1]))' "$version"; then
        echo "/api/$endpoint 未返回预期版本 ${version}，暂停生产交付。" >&2
        exit 1
    fi
done
printf 'Lighting %s 版本核验通过。\n' "$version"
