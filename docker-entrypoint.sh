#!/bin/sh
# Portkey 容器入口：首启自动初始化，然后启动服务。
# 工作目录为 /data（持久卷），portkey.toml 与 data/ 均落在此。
set -e

cd /data

# 卷里还没有配置 → 生成默认 portkey.toml + data/ 目录与内置模板。
# init 幂等：已存在则跳过，不覆盖用户改过的密码。
if [ ! -f portkey.toml ]; then
  portkey init
  echo "⚠ 已生成默认 portkey.toml（默认密码 changeme）。"
  echo "  请编辑宿主机 ./data/portkey.toml 修改密码后重启容器。"
fi

# exec 让 portkey 成为前台进程，由 tini 转发信号实现优雅退出。
exec portkey start
