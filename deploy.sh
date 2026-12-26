#!/usr/bin/env bash

# 产品版本从 1.0.0 递增。镜像标签、推送与重启仍由现场部署脚本管理。
#
# 用法：
#   ./deploy.sh            构建并重启
#   ./deploy.sh --push     构建后推送镜像到 Harbor 再重启
#   ./deploy.sh --help     帮助
set -Eeuo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
exec bash "$root/scripts/release/versioned-build.sh" "$@"
