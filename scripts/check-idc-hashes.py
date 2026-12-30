#!/usr/bin/env python3
"""校验 IDC 整包资源的 hash/大小与 /api/files/{id} 实际字节一致。

用法：
  python scripts/check-idc-hashes.py [--idc http://127.0.0.1:21000]
  python scripts/check-idc-hashes.py --fix [--admin-user admin --admin-pass admin123]

--fix 会把校验失败的资源按实际字节重新上传（由 IDC 重新计算 SHA-256 并重建 manifest），
再删除旧记录并调用 /api/sync 通知门店；不会改动 hash 正常的资源。
"""
import argparse
import hashlib
import json
import sys
import urllib.error
import urllib.parse
import urllib.request

OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def request(url, method="GET", data=None, headers=None, timeout=60):
    req = urllib.request.Request(url, data=data, method=method, headers=headers or {})
    with OPENER.open(req, timeout=timeout) as resp:
        return resp.read()


def get_json(base, path):
    return json.loads(request(base + path).decode("utf-8"))


def post_json(base, path, payload, token=""):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["X-Admin-Token"] = token
    return json.loads(request(base + path, "POST", json.dumps(payload).encode("utf-8"), headers).decode("utf-8"))


def multipart(fields, file_field, file_name, file_bytes):
    boundary = "----NetBarHashFix" + hashlib.sha256(file_bytes[:1024]).hexdigest()[:16]
    parts = []
    for key, val in fields.items():
        parts.append(
            ("--" + boundary + "\r\n"
             + 'Content-Disposition: form-data; name="' + key + '"\r\n\r\n'
             + str(val) + "\r\n").encode("utf-8")
        )
    parts.append(
        ("--" + boundary + "\r\n"
         + 'Content-Disposition: form-data; name="' + file_field + '"; filename="' + file_name + '"\r\n'
         + "Content-Type: application/octet-stream\r\n\r\n").encode("utf-8")
    )
    parts.append(file_bytes)
    parts.append(("\r\n--" + boundary + "--\r\n").encode("utf-8"))
    return b"".join(parts), "multipart/form-data; boundary=" + boundary


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--idc", default="http://127.0.0.1:21000")
    ap.add_argument("--fix", action="store_true")
    ap.add_argument("--admin-user", default="admin")
    ap.add_argument("--admin-pass", default="admin123")
    args = ap.parse_args()
    base = args.idc.rstrip("/")

    try:
        manifest = get_json(base, "/api/manifest")
    except Exception as exc:
        print("获取 IDC manifest 失败:", exc, file=sys.stderr)
        return 2
    resources = manifest.get("resources") or []
    checked = 0
    bad = []
    for res in resources:
        rid = res.get("id", "")
        want = res.get("hash", "")
        # 网页类资源（launch_type=url / size=0）无整包文件，hash 只是编码派生值，不参与整包校验。
        if not rid or not want or res.get("launch_type") == "url" or int(res.get("size") or 0) <= 0:
            continue
        checked += 1
        try:
            data = request(base + "/api/files/" + urllib.parse.quote(rid))
        except Exception as exc:
            print("FAIL %s (%s) 下载失败: %s" % (rid, res.get("code", ""), exc))
            bad.append((res, None))
            continue
        got = hashlib.sha256(data).hexdigest()
        size_ok = (not res.get("size")) or int(res["size"]) == len(data)
        if got == want and size_ok:
            print("PASS %s (%s) %d bytes" % (rid, res.get("code", ""), len(data)))
        else:
            print("FAIL %s (%s) hash=%s actual=%s size=%s actual=%s"
                  % (rid, res.get("code", ""), want[:12], got[:12], res.get("size"), len(data)))
            bad.append((res, data))

    print("IDC 整包校验：%d 项，通过 %d，失败 %d" % (checked, checked - len(bad), len(bad)))
    if not bad:
        return 0
    if not args.fix:
        print("使用 --fix 按实际字节重建资源与 manifest", file=sys.stderr)
        return 1

    token = post_json(base, "/api/login", {"username": args.admin_user, "password": args.admin_pass}).get("token", "")
    if not token:
        print("管理员登录失败，无法修复", file=sys.stderr)
        return 2
    for res, data in bad:
        if data is None:
            print("SKIP 修复 %s：无法下载原始字节" % res.get("id"))
            continue
        fields = {
            "kind": res.get("kind", "game"),
            "name": res.get("name", ""),
            "lang": res.get("lang", ""),
            "version": res.get("version", "1"),
            "code": res.get("code", ""),
            "category": res.get("category", ""),
            "platform": res.get("platform", ""),
            "launch_type": res.get("launch_type", "file"),
            "launch_args": res.get("launch_args", ""),
            "source": res.get("source", ""),
        }
        body, ctype = multipart(fields, "file", res.get("file", "package.zip"), data)
        created = json.loads(request(
            base + "/api/resources", "POST", body,
            {"Content-Type": ctype, "X-Admin-Token": token},
        ).decode("utf-8"))
        req = urllib.request.Request(base + "/api/resources/" + urllib.parse.quote(res["id"]), method="DELETE",
                                     headers={"X-Admin-Token": token})
        with OPENER.open(req, timeout=60) as resp:
            resp.read()
        print("FIXED %s -> %s (hash=%s)" % (res["id"], created.get("id", ""), str(created.get("hash", ""))[:12]))
    post_json(base, "/api/sync", {}, token)
    return main_check_after_fix(base)


def main_check_after_fix(base):
    manifest = get_json(base, "/api/manifest")
    bad = 0
    for res in manifest.get("resources") or []:
        want = res.get("hash", "")
        if not want or res.get("launch_type") == "url" or int(res.get("size") or 0) <= 0:
            continue
        data = request(base + "/api/files/" + urllib.parse.quote(res["id"]))
        if hashlib.sha256(data).hexdigest() != want:
            bad += 1
    print("修复后复检：失败 %d" % bad)
    return 0 if bad == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
