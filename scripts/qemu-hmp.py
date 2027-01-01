#!/usr/bin/env python3
"""QEMU HMP 监视器 TCP 辅助工具（仅 Python 标准库）。

配合 QEMU 的 `-monitor tcp:127.0.0.1:<port>,server=on,wait=off` 使用，支持：
- 发送原始 HMP 命令、按键组合（sendkey）与逐字符键入（含大写/符号映射）；
- screendump 抓屏并转换为 PNG（无需外部图片工具）；
- 间隔连发同一按键（UEFI 光驱「Press any key」等引导按键窗口）；
- 相对鼠标移动/点击（适用于 PS/2 等相对指针设备，需按实际窗口校准 --scale）。

示例：
  python scripts/qemu-hmp.py shot 27421 out.png
  python scripts/qemu-hmp.py key 27421 shift-f10,ret
  python scripts/qemu-hmp.py type 27421 "cmd" --enter
  python scripts/qemu-hmp.py raw 27421 info status
  python scripts/qemu-hmp.py spam 27421 25 --key spc
  python scripts/qemu-hmp.py click 27421 640 400 --scale 2.1

说明：HMP sendkey 键名只接受小写，大写字母映射为 shift-<lower>；各字符间留一点
间隔（默认 0.06s）可避免客户机来不及处理而丢字符。抓屏/发送按键会切换键盘鼠标
焦点到该虚拟机监视器对应的输入设备。
"""
import argparse
import socket
import struct
import sys
import tempfile
import time
import zlib

KEYMAP = {
    " ": "spc", "\\": "backslash", ".": "dot", "/": "slash", "-": "minus",
    ";": "semicolon", "=": "equal", ",": "comma", "'": "apostrophe",
    ":": "shift-semicolon", "_": "shift-minus", '"': "shift-apostrophe",
    "!": "shift-1", "@": "shift-2", "#": "shift-3", "$": "shift-4",
    "%": "shift-5", "^": "shift-6", "&": "shift-7", "*": "shift-8",
    "(": "shift-9", ")": "shift-0", "|": "shift-backslash",
    "<": "shift-comma", ">": "shift-dot", "?": "shift-slash", "+": "shift-equal",
    "\n": "ret", "\t": "tab",
}


def keys_for(ch):
    if ch in KEYMAP:
        return [KEYMAP[ch]]
    if "a" <= ch <= "z" or "0" <= ch <= "9":
        return [ch]
    if "A" <= ch <= "Z":
        return ["shift-" + ch.lower()]
    return []


class Hmp:
    def __init__(self, port, timeout=5.0):
        self.s = socket.create_connection(("127.0.0.1", port), timeout=timeout)
        time.sleep(0.3)
        self.s.settimeout(0.25)
        try:
            self.s.recv(65536)
        except OSError:
            pass

    def cmd(self, command, wait=0.12, drain=True):
        self.s.sendall((command + "\n").encode("utf-8"))
        time.sleep(wait)
        if drain:
            try:
                self.s.recv(65536)
            except OSError:
                pass

    def close(self):
        self.s.close()


def ppm_path_for(out):
    """HMP screendump 输出 PPM；路径含空格时用双引号包住。"""
    path = out.replace("\\", "/")
    if " " in path:
        return '"' + path + '"'
    return path


def convert_ppm_to_png(src, dst):
    data = open(src, "rb").read()
    idx = 0
    tokens = []
    while len(tokens) < 4:
        while data[idx:idx + 1].isspace():
            idx += 1
        if data[idx:idx + 1] == b"#":
            while data[idx:idx + 1] != b"\n":
                idx += 1
            continue
        start = idx
        while not data[idx:idx + 1].isspace():
            idx += 1
        tokens.append(data[start:idx])
    magic, w, h = tokens[0], int(tokens[1]), int(tokens[2])
    idx += 1
    if magic != b"P6":
        raise ValueError("unsupported PPM magic: %r" % magic)
    raw = data[idx:idx + w * h * 3]
    if len(raw) != w * h * 3:
        raise ValueError("truncated PPM data: %d != %d" % (len(raw), w * h * 3))

    def chunk(tag, payload):
        c = struct.pack(">I", len(payload)) + tag + payload
        return c + struct.pack(">I", zlib.crc32(tag + payload) & 0xFFFFFFFF)

    scan = bytearray()
    for y in range(h):
        scan.append(0)
        scan += raw[y * w * 3:(y + 1) * w * 3]
    png = b"\x89PNG\r\n\x1a\n"
    png += chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(bytes(scan), 6))
    png += chunk(b"IEND", b"")
    with open(dst, "wb") as f:
        f.write(png)
    return w, h


def do_shot(port, out, keep_ppm=False):
    ppm = out + ".ppm" if keep_ppm else tempfile.mktemp(suffix=".ppm", prefix="qemu-hmp-")
    h = Hmp(port)
    try:
        h.cmd("screendump " + ppm_path_for(ppm), wait=0.2)
    finally:
        h.close()
    deadline = time.time() + 5
    while time.time() < deadline:
        try:
            if open(ppm, "rb").read(2) == b"P6":
                break
        except OSError:
            pass
        time.sleep(0.1)
    if out.lower().endswith(".ppm"):
        if ppm != out:
            import shutil
            shutil.move(ppm, out)
        print("wrote", out)
        return
    try:
        w, hgt = convert_ppm_to_png(ppm, out)
        print("wrote %s (%dx%d)" % (out, w, hgt))
    finally:
        if not keep_ppm and ppm != out:
            try:
                import os
                os.remove(ppm)
            except OSError:
                pass


def do_type(port, text, delay, enter):
    h = Hmp(port)
    try:
        for ch in text:
            keys = keys_for(ch)
            if not keys:
                sys.stderr.write("warn: unsupported char %r skipped\n" % ch)
                continue
            for k in keys:
                h.cmd("sendkey " + k, wait=delay)
        if enter:
            h.cmd("sendkey ret", wait=0.2)
    finally:
        h.close()


def do_key(port, keys, delay):
    h = Hmp(port)
    try:
        for k in [x.strip() for x in keys.split(",") if x.strip()]:
            h.cmd("sendkey " + k, wait=delay)
    finally:
        h.close()


def do_click(port, x, y, scale, clamp, button):
    h = Hmp(port)
    try:
        if clamp:
            h.cmd("mouse_move -6000 -6000", wait=0.1)
            h.cmd("mouse_move -6000 -6000", wait=0.1)
        dx, dy = int(x / scale), int(y / scale)
        while dx or dy:
            sx = max(-40, min(40, dx))
            sy = max(-40, min(40, dy))
            h.cmd("mouse_move %d %d" % (sx, sy), wait=0.04)
            dx -= sx
            dy -= sy
        h.cmd("mouse_button %d" % button, wait=0.1)
        h.cmd("mouse_button 0", wait=0.1)
    finally:
        h.close()


def do_spam(port, seconds, key, interval, wait_connect):
    """连接 monitor 后按间隔连发同一个按键（如 UEFI 光驱「Press any key」引导窗口）。"""
    deadline = time.time() + wait_connect
    while True:
        try:
            h = Hmp(port)
            break
        except OSError:
            if time.time() >= deadline:
                raise
            time.sleep(0.05)
    try:
        end = time.time() + seconds
        while time.time() < end:
            h.cmd("sendkey " + key, wait=interval, drain=False)
    finally:
        h.close()


def main():
    ap = argparse.ArgumentParser(description="QEMU HMP 监视器 TCP 辅助工具")
    sub = ap.add_subparsers(dest="action", required=True)

    p_raw = sub.add_parser("raw", help="发送一条原始 HMP 命令")
    p_raw.add_argument("port", type=int)
    p_raw.add_argument("command", nargs=argparse.REMAINDER)

    p_key = sub.add_parser("key", help="发送按键组合（逗号分隔，如 shift-f10,ret）")
    p_key.add_argument("port", type=int)
    p_key.add_argument("keys")
    p_key.add_argument("--delay", type=float, default=0.08)

    p_type = sub.add_parser("type", help="逐字符键入文本（大写/符号自动映射）")
    p_type.add_argument("port", type=int)
    p_type.add_argument("text")
    p_type.add_argument("--delay", type=float, default=0.06)
    p_type.add_argument("--enter", action="store_true", help="最后补发 Enter")

    p_shot = sub.add_parser("shot", help="抓屏并保存 PNG（或 PPM）")
    p_shot.add_argument("port", type=int)
    p_shot.add_argument("out", help="输出文件（.png 或 .ppm）")
    p_shot.add_argument("--keep-ppm", action="store_true")

    p_click = sub.add_parser("click", help="移动鼠标并左键点击（相对指针设备）")
    p_click.add_argument("port", type=int)
    p_click.add_argument("x", type=int)
    p_click.add_argument("y", type=int)
    p_click.add_argument("--scale", type=float, default=2.1, help="HMP mouse_move 单位到像素的校准系数（默认 2.1）")
    p_click.add_argument("--no-clamp", action="store_true", help="不先移回左上角")
    p_click.add_argument("--button", type=int, default=1)

    p_spam = sub.add_parser("spam", help="每隔一段时间连发同一个按键（如 UEFI 光驱按任意键提示）")
    p_spam.add_argument("port", type=int)
    p_spam.add_argument("seconds", type=float)
    p_spam.add_argument("--key", default="spc", help="HMP 键名（默认 spc）")
    p_spam.add_argument("--interval", type=float, default=0.3)
    p_spam.add_argument("--wait-connect", type=float, default=30.0, help="等待 monitor 端口可连的最长时间（秒）")

    args = ap.parse_args()
    if args.action == "raw":
        h = Hmp(args.port)
        cmd = " ".join(args.command)
        h.s.sendall((cmd + "\n").encode("utf-8"))
        time.sleep(0.4)
        h.s.settimeout(0.4)
        out = b""
        while True:
            try:
                chunk = h.s.recv(65536)
            except OSError:
                break
            if not chunk:
                break
            out += chunk
        h.close()
        sys.stdout.buffer.write(out)
    elif args.action == "key":
        do_key(args.port, args.keys, args.delay)
    elif args.action == "type":
        do_type(args.port, args.text, args.delay, args.enter)
    elif args.action == "shot":
        do_shot(args.port, args.out, args.keep_ppm)
    elif args.action == "click":
        do_click(args.port, args.x, args.y, args.scale, not args.no_clamp, args.button)
    elif args.action == "spam":
        do_spam(args.port, args.seconds, args.key, args.interval, args.wait_connect)


if __name__ == "__main__":
    main()
