#!/usr/bin/env python3
"""将 qcow2 磁盘镜像转换为 disklessd 需要的 raw 原始镜像（仅依赖 Python 标准库）。

用法：python qcow2-to-raw.py <输入.qcow2> <输出.img>

支持：qcow2 v2/v3、标准簇与压缩簇（raw DEFLATE / zlib，QEMU 默认压缩格式）。
拒绝：后备文件（backing file）、加密、外部数据文件、扩展 L2 条目（Extended L2）、zstd 压缩、快照。
适用场景：Ubuntu 24.04 cloud image（noble-server-cloudimg-amd64.img）等标准云镜像。
若本机有 qemu-img，优先使用 `qemu-img convert -f qcow2 -O raw in out`。
"""
import os
import struct
import sys
import zlib

MAGIC = b"QFI\xfb"
L1_OFFSET_MASK = 0x00FFFFFFFFFFFE00
L2_OFFSET_MASK = 0x00FFFFFFFFFFFE00
L2_COMPRESSED = 1 << 62
L2_ZERO = 1


def fail(msg):
    raise SystemExit("qcow2-to-raw: " + msg)


def main():
    if len(sys.argv) != 3:
        sys.stderr.write("用法：python qcow2-to-raw.py <输入.qcow2> <输出.img>\n")
        return 2
    src, dst = sys.argv[1], sys.argv[2]
    if os.path.abspath(src) == os.path.abspath(dst):
        fail("输入与输出不能是同一文件")

    with open(src, "rb") as f:
        hdr = f.read(112)
        if len(hdr) < 72 or hdr[:4] != MAGIC:
            fail("不是 qcow2 镜像（magic 应为 QFI\\xfb）")
        (
            _magic,
            version,
            backing_off,
            backing_size,
            cluster_bits,
            vsize,
            crypt_method,
            l1_size,
            l1_off,
            _rc_off,
            _rc_clusters,
            nb_snapshots,
            _snap_off,
        ) = struct.unpack(">4sIQIIQIIQQIIQ", hdr[:72])
        if version not in (2, 3):
            fail("不支持的 qcow2 版本：%d" % version)
        if backing_off or backing_size:
            fail("镜像带 backing file，不能直接转换")
        if crypt_method != 0:
            fail("镜像已加密（crypt_method=%d），不支持" % crypt_method)
        if nb_snapshots:
            fail("镜像含内部快照，不支持，请先在 QEMU 中删除快照")
        if not (9 <= cluster_bits <= 21):
            fail("异常 cluster_bits：%d" % cluster_bits)

        if version == 3:
            incompat, _compat, _autoclear, _refcount_order, _hdr_len = struct.unpack(
                ">QQQII", hdr[72:104]
            )
            compression_type = hdr[104] if len(hdr) >= 105 else 0
        else:
            incompat = 0
            compression_type = 0
        allowed_incompat = (1 << 0) | (1 << 3)  # dirty bit 可读；Compression type 见下
        if incompat & ~allowed_incompat:
            fail(
                "包含不支持的 incompatible_features=0x%x（外部数据/扩展 L2/corrupt 等）"
                % incompat
            )
        if compression_type != 0:
            fail("不支持的压缩算法 compression_type=%d（仅支持 deflate）" % compression_type)

        cluster_size = 1 << cluster_bits
        if vsize <= 0:
            fail("虚拟磁盘大小无效")
        if l1_size <= 0 or l1_size > (1 << 24):
            fail("L1 表大小异常：%d" % l1_size)

        f.seek(l1_off)
        l1_raw = f.read(l1_size * 8)
        if len(l1_raw) != l1_size * 8:
            fail("读取 L1 表失败")
        l1 = struct.unpack(">%dQ" % l1_size, l1_raw)

        entries_per_l2 = cluster_size // 8
        x = 62 - (cluster_bits - 8)
        comp_offset_mask = (1 << x) - 1
        comp_extra_mask = (1 << (62 - x)) - 1
        total_clusters = (vsize + cluster_size - 1) // cluster_size

        print(
            "qcow2: 虚拟大小 %d 字节（%.1f MiB），簇 %d 字节，L1 %d 项，压缩=%s"
            % (
                vsize,
                vsize / 1048576.0,
                cluster_size,
                l1_size,
                "deflate" if incompat & (1 << 3) or compression_type == 0 else "?",
            )
        )

        out = open(dst, "wb")
        try:
            written = 0
            compressed = 0
            progress_step = max(1, total_clusters // 10)
            for i, l1e in enumerate(l1):
                l2_off = l1e & L1_OFFSET_MASK
                if l2_off == 0:
                    continue
                f.seek(l2_off)
                l2_raw = f.read(cluster_size)
                if len(l2_raw) != cluster_size:
                    fail("读取 L2 表失败（偏移 %d）" % l2_off)
                l2 = struct.unpack(">%dQ" % entries_per_l2, l2_raw)
                base = i * entries_per_l2
                for j, e in enumerate(l2):
                    idx = base + j
                    if idx >= total_clusters:
                        break
                    if e & L2_COMPRESSED:
                        coff = e & comp_offset_mask
                        extra = (e >> x) & comp_extra_mask
                        # 压缩数据从 coff 开始，占用包含 coff 的扇区 + extra 个后续扇区，
                        # 末尾按扇区补齐，因此实际读取长度需减去 coff 在扇区内的偏移。
                        csize = (extra + 1) * 512 - (coff & 511)
                        f.seek(coff)
                        comp = f.read(csize)
                        if len(comp) != csize:
                            fail("读取压缩簇失败（偏移 %d，长度 %d）" % (coff, csize))
                        dec = zlib.decompressobj(-15)
                        data = dec.decompress(comp, cluster_size)
                        if len(data) < cluster_size:
                            data += b"\x00" * (cluster_size - len(data))
                        out.seek(idx * cluster_size)
                        out.write(data)
                        compressed += 1
                        written += 1
                    elif e & L2_ZERO:
                        # 全零簇：raw 未写区域天然为 0，浪费空间不写
                        continue
                    else:
                        off = e & L2_OFFSET_MASK
                        if off:
                            f.seek(off)
                            data = f.read(cluster_size)
                            if len(data) < cluster_size:
                                fail("读取数据簇失败（偏移 %d）" % off)
                            out.seek(idx * cluster_size)
                            out.write(data)
                            written += 1
                    if idx % progress_step == 0:
                        sys.stderr.write(
                            "  进度 %.0f%%（已写簇 %d，其中压缩 %d）\n"
                            % (100.0 * idx / total_clusters, written, compressed)
                        )
                        sys.stderr.flush()
            out.truncate(vsize)
            out.flush()
            os.fsync(out.fileno())
        finally:
            out.close()

    got = os.path.getsize(dst)
    if got != vsize:
        fail("输出大小异常：期望 %d，实际 %d" % (vsize, got))
    print(
        "完成：%s（%d 字节 = %.2f GiB，写入簇 %d / 压缩簇 %d）"
        % (dst, got, got / 1073741824.0, written, compressed)
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
