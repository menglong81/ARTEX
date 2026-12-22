#!/usr/bin/env bash
# 获取 ARTEX 隧道工具（chisel / suo5）及其 payload，放到 data/tools/。
#
# 用法（在 ARTEX 仓库根目录执行）：
#   ./scripts/fetch-tunnel-tools.sh            # 自动识别本机架构
#   ARCH=amd64 ./scripts/fetch-tunnel-tools.sh # 显式指定（部署到另一台机器时）
#   FORCE=1 ./scripts/fetch-tunnel-tools.sh    # 已存在也重新下载
#
# 放入位置与运行时解析顺序一致（见 server/tunnel.go initTunnels）：
#   data/tools/chisel          ← chisel 二进制（反向隧道，目标需能出网）
#   data/tools/suo5            ← suo5 二进制（入站 HTTP 隧道，目标无需出网）
#   data/tools/suo5-payloads/  ← suo5.php / suo5.jsp / suo5.aspx（写到 webshell 同目录）
#
# 哈希校验：packaging/tools-manifest.json 为 chisel / suo5 钉了 linux/amd64 的
# sha256。下载平台与清单一致且清单有哈希时，校验失败即中止（防止下载损坏或被替换）；
# 平台不一致（如本机 arm64）或清单未钉时只提示"未钉"，不中止——artex doctor 同样只警告。
set -euo pipefail

cd "$(dirname "$0")/.."

CHISEL_VERSION="${CHISEL_VERSION:-1.13.1}"
SUO5_VERSION="${SUO5_VERSION:-2.2.0}"
TOOLS_DIR="${TOOLS_DIR:-data/tools}"
MANIFEST="packaging/tools-manifest.json"

arch="${ARCH:-}"
if [ -z "$arch" ]; then
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "不支持的架构 $(uname -m)，请用 ARCH=amd64|arm64 指定" >&2; exit 1 ;;
  esac
fi
platform="linux/${arch}"

mkdir -p "$TOOLS_DIR" "$TOOLS_DIR/suo5-payloads"

# pinned_sha <tool-name> → 打印 "<sha256 或空>" ；清单缺失时打印空。
pinned_sha() {
  [ -f "$MANIFEST" ] || { echo ""; return; }
  python3 -I - "$MANIFEST" "$1" "$platform" <<'PY'
import json, sys
manifest, name, platform = sys.argv[1], sys.argv[2], sys.argv[3]
try:
    tools = json.load(open(manifest, encoding="utf-8")).get("tools", [])
except Exception:
    print(""); sys.exit(0)
for t in tools:
    if t.get("name") == name:
        p = t.get("platform", "")
        sha = (t.get("sha256") or "").strip().lower()
        if sha and p in ("", "any", platform):
            print(sha)
        else:
            print("")
        sys.exit(0)
print("")
PY
}

# verify <tool-name> <file> [strict]：有钉的哈希就校验，否则提示未钉。
# strict=1 时校验失败退出 1；否则只警告（与 artex doctor 对哈希不匹配只警告一致）。
verify() {
  local name="$1" file="$2" strict="${3:-0}" want have
  want="$(pinned_sha "$name")"
  if [ -z "$want" ]; then
    echo "  哈希：未钉（清单无 ${platform} 的 sha256），跳过校验"
    return
  fi
  have="$(shasum -a 256 "$file" | awk '{print $1}')"
  if [ "$have" != "$want" ]; then
    echo "  哈希不匹配：$name 期望 $want，实际 $have" >&2
    echo "  清单里的 ${name} 哈希来自一次自编译部署（见 ${MANIFEST} 注释），官方发布版对不上属预期；artex doctor 同样只警告。" >&2
    [ "$strict" = "1" ] && return 1
    return 0
  fi
  echo "  哈希：OK（与清单一致）"
}

fetch() { # fetch <url> <dest>
  local url="$1" dest="$2"
  if [ -s "$dest" ] && [ "${FORCE:-0}" != "1" ]; then
    echo "  已存在，跳过: $dest"
    return
  fi
  echo "  下载 $url"
  curl -fsSL --retry 3 -o "$dest.tmp" "$url"
  mv "$dest.tmp" "$dest"
}

echo "==> chisel v${CHISEL_VERSION} (${platform})"
if [ -s "$TOOLS_DIR/chisel" ] && [ "${FORCE:-0}" != "1" ]; then
  echo "  已存在，跳过: $TOOLS_DIR/chisel"
else
  chisel_gz="$TOOLS_DIR/chisel.gz"
  fetch "https://github.com/jpillora/chisel/releases/download/v${CHISEL_VERSION}/chisel_${CHISEL_VERSION}_linux_${arch}.gz" "$chisel_gz"
  # gunzip -k 解压为同名去 .gz 文件，即 data/tools/chisel
  gunzip -kf "$chisel_gz"
  rm -f "$chisel_gz"
  chmod +x "$TOOLS_DIR/chisel"
  # chisel 清单哈希来自自编译部署，官方版必然不匹配 → 只警告不中止。
  verify chisel "$TOOLS_DIR/chisel" 0
fi

echo "==> suo5 v${SUO5_VERSION} (${platform})"
fetch "https://github.com/zema1/suo5/releases/download/v${SUO5_VERSION}/suo5-linux-${arch}" "$TOOLS_DIR/suo5"
chmod +x "$TOOLS_DIR/suo5"
# suo5 清单哈希与官方 v2.2.0 发布版一致 → 严格校验，损坏即中止。
verify suo5 "$TOOLS_DIR/suo5" 1

echo "==> suo5 payloads v${SUO5_VERSION}"
# payload 不在发布包里，在源码的 assets/<lang>/ 下；扁平化成运行时期望的文件名。
src="$(mktemp -d)"
trap 'rm -rf "$src"' EXIT
curl -fsSL --retry 3 -o "$src/suo5-src.tgz" \
  "https://codeload.github.com/zema1/suo5/tar.gz/refs/tags/v${SUO5_VERSION}"
tar -xzf "$src/suo5-src.tgz" -C "$src"
for pair in "php/suo5.php" "java/suo5.jsp" "dotnet/suo5.aspx"; do
  name="$(basename "$pair")"
  if [ -s "$TOOLS_DIR/suo5-payloads/$name" ] && [ "${FORCE:-0}" != "1" ]; then
    echo "  已存在，跳过: $TOOLS_DIR/suo5-payloads/$name"
    continue
  fi
  cp "$src/suo5-${SUO5_VERSION#v}/assets/$pair" "$TOOLS_DIR/suo5-payloads/$name"
  echo "  写入 $TOOLS_DIR/suo5-payloads/$name"
done

echo
echo "完成。当前 data/tools："
ls -la "$TOOLS_DIR" "$TOOLS_DIR/suo5-payloads"
echo
echo "可运行 \`artex doctor\` 或 \`docker compose exec artex ./artex doctor\` 核对隧道工具状态。"
