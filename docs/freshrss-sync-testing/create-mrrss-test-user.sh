#!/usr/bin/env bash
# 在 FreshRSS 服务器上建立 MrRSS 联调专用测试账户 mrrss_test。
# 只新增这个账户，不改动其他账户、系统配置、Caddy 或网络设置。
# 登录密码和 API 密码在服务器上随机生成，只显示一次，不会写进任何文件。
set -euo pipefail

# 用下划线：FreshRSS 网页端新建带连字符的用户名会出错（联调时实测）。
TEST_USER=mrrss_test

# 找到 FreshRSS：可用 FR_DIR=/path/to/FreshRSS 指定直接安装的目录，
# 否则自动寻找名字里带 freshrss 的 Docker 容器。
if [ -n "${FR_DIR:-}" ]; then
  MODE=direct
elif command -v docker >/dev/null 2>&1; then
  CONTAINER=$(docker ps --format '{{.Names}} {{.Image}}' | awk 'tolower($0) ~ /freshrss/ {print $1; exit}')
  [ -n "$CONTAINER" ] || { echo "没有找到 FreshRSS 容器。请用 FR_DIR=FreshRSS目录 重新运行。"; exit 1; }
  MODE=docker
  FR_DIR=$(docker exec "$CONTAINER" sh -c 'for d in /var/www/FreshRSS /app/www/public /usr/share/freshrss; do [ -f "$d/cli/create-user.php" ] && echo "$d" && break; done')
  [ -n "$FR_DIR" ] || { echo "容器 $CONTAINER 中没有找到 FreshRSS 命令行工具。"; exit 1; }
else
  for d in /var/www/FreshRSS /usr/share/freshrss /srv/FreshRSS; do
    [ -f "$d/cli/create-user.php" ] && FR_DIR=$d && break
  done
  [ -n "${FR_DIR:-}" ] || { echo "没有找到 FreshRSS。请用 FR_DIR=FreshRSS目录 重新运行。"; exit 1; }
  MODE=direct
fi

# 以 FreshRSS 数据目录的所有者身份运行，文件权限与网页端一致。
if [ "$MODE" = docker ]; then
  OWNER=$(docker exec "$CONTAINER" stat -c %U "$FR_DIR/data")
  fr() { docker exec -u "$OWNER" -w "$FR_DIR" "$CONTAINER" php "$@"; }
  echo "FreshRSS：Docker 容器 $CONTAINER（$FR_DIR，用户 $OWNER）"
else
  OWNER=$(stat -c %U "$FR_DIR/data")
  if [ "$(id -un)" = "$OWNER" ]; then
    fr() { (cd "$FR_DIR" && php "$@"); }
  else
    fr() { (cd "$FR_DIR" && sudo -u "$OWNER" php "$@"); }
  fi
  echo "FreshRSS：$FR_DIR（用户 $OWNER）"
fi

if fr cli/list-users.php | grep -x "$TEST_USER" >/dev/null; then
  echo "账户 $TEST_USER 已经存在，没有做任何改动。"
  echo "如需重建，先删除：在网页「管理 → 用户管理」中删除，或运行本脚本末尾提示的删除命令。"
  exit 1
fi

OPML=$(mktemp)
trap 'rm -f "$OPML"' EXIT
cat > "$OPML" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0"><head><title>MrRSS 联调测试</title></head><body>
<outline text="测试A">
<outline text="阮一峰的网络日志" type="rss" xmlUrl="https://www.ruanyifeng.com/blog/atom.xml"/>
<outline text="少数派" type="rss" xmlUrl="https://sspai.com/feed"/>
</outline>
<outline text="FreshRSS releases" type="rss" xmlUrl="https://github.com/FreshRSS/FreshRSS/releases.atom"/>
</body></opml>
EOF
chmod 644 "$OPML"
if [ "$MODE" = docker ]; then
  docker cp "$OPML" "$CONTAINER:/tmp/mrrss-test.opml"
  IMPORT_FILE=/tmp/mrrss-test.opml
else
  IMPORT_FILE=$OPML
fi

PASSWORD=$(openssl rand -hex 10)
API_PASSWORD=$(openssl rand -hex 10)

fr cli/create-user.php --user "$TEST_USER" --password "$PASSWORD" --api-password "$API_PASSWORD" --language zh-CN --no-default-feeds
fr cli/import-for-user.php --user "$TEST_USER" --filename "$IMPORT_FILE"
fr cli/actualize-user.php --user "$TEST_USER" || echo "（首次抓取有订阅失败，FreshRSS 会在下次定时刷新时重试）"
[ "$MODE" = docker ] && docker exec "$CONTAINER" rm -f /tmp/mrrss-test.opml

echo
echo "================ 测试账户已建好 ================"
echo "用户名：   $TEST_USER"
echo "登录密码： $PASSWORD     （网页登录用）"
echo "API 密码： $API_PASSWORD     （Fiery Feeds 和 MrRSS 测试版用）"
echo "分类「测试A」2 个订阅 + 默认分类 1 个订阅"
echo "请自己保存这两个密码，不要发到聊天里。"
echo
if [ "$MODE" = docker ]; then
  echo "测试结束后删除：docker exec -u $OWNER -w $FR_DIR $CONTAINER php cli/delete-user.php --user $TEST_USER"
else
  echo "测试结束后删除：在 $FR_DIR 目录以 $OWNER 身份运行 php cli/delete-user.php --user $TEST_USER"
fi
