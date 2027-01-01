#!/usr/bin/env bash
# 生成 Android 发布签名 keystore（遵循 developer.android.com 官方签名要求：
# RSA ≥2048、有效期到 2033-10 之后，这里取 10950 天 ≈ 30 年）。
# 证书主题使用项目信息：三叶芽（3ziye 开源组织）· y-mobile 网吧服务移动端。
#
# 用法：bash scripts/android-keystore.sh
#   ANDROID_KEYSTORE=<路径>    默认 certs/android-release.jks（certs/ 已 gitignore）
#   ANDROID_STORE_PASS=<密码>  默认 netbar-dev（开发默认，与 Windows 代码签名开发证书一致；
#                              生产发布必须替换，并离线备份 keystore——丢失将无法再更新同一应用）
#   ANDROID_KEY_ALIAS=<别名>   默认 netbar-mobile
#   已存在时不覆盖（先删除或换 ANDROID_KEYSTORE）。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
KS="${ANDROID_KEYSTORE:-$ROOT/certs/android-release.jks}"
PASS="${ANDROID_STORE_PASS:-netbar-dev}"
ALIAS="${ANDROID_KEY_ALIAS:-netbar-mobile}"

if [ -f "$KS" ]; then
  echo "keystore 已存在：$KS（不覆盖；如需重建请先删除或改 ANDROID_KEYSTORE）" >&2
  exit 1
fi
mkdir -p "$(dirname "$KS")"

# keytool 优先取 Android Studio 自带 JBR，其次 PATH 上的 keytool。
KEYTOOL="$(command -v keytool || true)"
for jbr in "/c/Program Files/Android/Android Studio/jbr/bin/keytool.exe" \
           "/d/Program Files/Android/Android Studio/jbr/bin/keytool.exe"; do
  [ -z "$KEYTOOL" ] && [ -f "$jbr" ] && KEYTOOL="$jbr"
done
if [ -z "$KEYTOOL" ]; then
  echo "错误：未找到 keytool（安装 JDK 17+ 或 Android Studio）" >&2
  exit 1
fi

"$KEYTOOL" -genkeypair -keystore "$KS" -alias "$ALIAS" \
  -keyalg RSA -keysize 2048 -validity 10950 \
  -storepass "$PASS" -keypass "$PASS" \
  -dname "CN=Sanye Netbar Mobile (y-mobile), OU=y-mobile, O=3ziye, C=CN"

echo "已生成 $KS（alias=$ALIAS）"
echo "请在 y-mobile/android/keystore.properties 写入（该文件不入库）："
echo "  storeFile=$KS"
echo "  storePassword=$PASS"
echo "  keyAlias=$ALIAS"
echo "  keyPassword=$PASS"
