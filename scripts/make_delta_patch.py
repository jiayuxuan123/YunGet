#!/usr/bin/env python3
"""
YunGet 跨端二进制增量补丁生成与自校验工具（YGDP v1 格式）。

格式说明（Python / Go / Kotlin 三端完全一致，零第三方原生依赖）：
  Header（88 字节，未压缩）：
    - Magic:     4B  b"YGDP"
    - Version:   4B  uint32 LE (= 1)
    - OldSize:   8B  uint64 LE
    - NewSize:   8B  uint64 LE
    - OldSHA256: 32B 原始旧包 SHA-256
    - NewSHA256: 32B 目标新包 SHA-256
  Payload（标准 gzip 流，按顺序编码操作指令）：
    - 0x01 COPY: uvarint(old_offset), uvarint(length)
    - 0x02 ADD:  uvarint(length), raw_bytes[length]
    - 0x03 DIFF: uvarint(old_offset), uvarint(length), delta_bytes[length]  # new = (old + delta) & 0xFF
    - 0x00 EOF

用法：
  python scripts/make_delta_patch.py --old old.apk --new new.apk --out app-arm64-v8a-2.8.5-to-2.8.6.apk.ygdp
"""

from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import json
import os
import re
import struct
import sys
from pathlib import Path

MAGIC = b"YGDP"
VERSION = 1
OP_EOF = 0x00
OP_COPY = 0x01
OP_ADD = 0x02
OP_DIFF = 0x03

HEADER_FMT = "<4sIQQ32s32s"
HEADER_SIZE = struct.calcsize(HEADER_FMT)
assert HEADER_SIZE == 88


def encode_uvarint(n: int) -> bytes:
    if n < 0:
        raise ValueError(f"negative uvarint: {n}")
    out = bytearray()
    while n >= 0x80:
        out.append((n & 0x7F) | 0x80)
        n >>= 7
    out.append(n)
    return bytes(out)


def decode_uvarint(stream: io.BufferedIOBase) -> int:
    shift = 0
    val = 0
    while True:
        b = stream.read(1)
        if not b:
            raise EOFError("unexpected EOF while decoding uvarint")
        byte = b[0]
        val |= (byte & 0x7F) << shift
        if (byte & 0x80) == 0:
            return val
        shift += 7
        if shift > 63:
            raise ValueError("uvarint overflow")


def build_chunk_index(old_data: bytes, block_size: int = 128) -> dict[bytes, list[int]]:
    """对旧包建立固定步长指纹索引，用于快速定位未改动块（如 APK 中 .so/资源与 EXE 中未变段）。"""
    index: dict[bytes, list[int]] = {}
    n = len(old_data)
    if n < 32:
        return index
    step = max(32, block_size)
    for off in range(0, n - 32 + 1, step):
        key = old_data[off : off + 32]
        bucket = index.get(key)
        if bucket is None:
            index[key] = [off]
        elif len(bucket) < 8:
            bucket.append(off)
    return index


def _try_build_diff(old_data: bytes, ref_off: int, target: bytearray) -> bytes | None:
    """若 target 与 old_data[ref_off:ref_off+len] 高度相似（常见于 PE/ELF/DEX 偏移重定位），返回字节差用于 OP_DIFF。"""
    n = len(target)
    if n < 24 or ref_off < 0 or ref_off + n > len(old_data):
        return None
    old_slice = old_data[ref_off : ref_off + n]
    # 快速抽样判定零差占比，避免对完全无关的新增段做全量逐字节相减
    sample_step = max(1, n // 256)
    sampled = 0
    zero_hits = 0
    for i in range(0, n, sample_step):
        sampled += 1
        if target[i] == old_slice[i]:
            zero_hits += 1
    if sampled == 0 or (zero_hits * 100) < (sampled * 32):
        return None
    return bytes((target[i] - old_slice[i]) & 0xFF for i in range(n))


def generate_patch_bytes(old_data: bytes, new_data: bytes, block_size: int = 128) -> bytes:
    old_sha = hashlib.sha256(old_data).digest()
    new_sha = hashlib.sha256(new_data).digest()
    header = struct.pack(HEADER_FMT, MAGIC, VERSION, len(old_data), len(new_data), old_sha, new_sha)

    index = build_chunk_index(old_data, block_size=block_size)
    old_len = len(old_data)
    new_len = len(new_data)

    raw_ops = bytearray()
    add_buf = bytearray()
    last_old_end = 0

    def flush_add(next_old_start: int = -1) -> None:
        if not add_buf:
            return
        n = len(add_buf)
        # 优先尝试与紧邻锚点对齐的 OP_DIFF（前锚点顺延 / 后锚点回推），大幅压缩重定位偏移变化
        candidates = []
        if 0 <= last_old_end <= old_len - n:
            candidates.append(last_old_end)
        if next_old_start >= n:
            back_off = next_old_start - n
            if back_off != last_old_end and back_off <= old_len - n:
                candidates.append(back_off)
        for ref_off in candidates:
            delta = _try_build_diff(old_data, ref_off, add_buf)
            if delta is not None:
                raw_ops.append(OP_DIFF)
                raw_ops.extend(encode_uvarint(ref_off))
                raw_ops.extend(encode_uvarint(n))
                raw_ops.extend(delta)
                add_buf.clear()
                return
        raw_ops.append(OP_ADD)
        raw_ops.extend(encode_uvarint(n))
        raw_ops.extend(add_buf)
        add_buf.clear()

    pos = 0
    min_copy = 48
    while pos < new_len:
        matched_off = -1
        matched_len = 0
        if pos + 32 <= new_len:
            cands = index.get(new_data[pos : pos + 32])
            if cands:
                for cand in cands:
                    # 先确认 32 字节完全命中，再向后最大扩展
                    if old_data[cand : cand + 32] != new_data[pos : pos + 32]:
                        continue
                    ml = 32
                    max_ext = min(old_len - cand, new_len - pos)
                    # 大步快速对齐 + 逐字节收尾，兼顾速度与精确长度
                    while ml + 4096 <= max_ext and old_data[cand + ml : cand + ml + 4096] == new_data[pos + ml : pos + ml + 4096]:
                        ml += 4096
                    while ml + 256 <= max_ext and old_data[cand + ml : cand + ml + 256] == new_data[pos + ml : pos + ml + 256]:
                        ml += 256
                    while ml < max_ext and old_data[cand + ml] == new_data[pos + ml]:
                        ml += 1
                    if ml > matched_len:
                        matched_len = ml
                        matched_off = cand
        if matched_len >= min_copy:
            # 若命中位置之前恰好有少量字节可向左扩展，回退 add_buf 扩大 COPY 区间
            back = 0
            max_back = min(len(add_buf), matched_off)
            while back < max_back and old_data[matched_off - 1 - back] == add_buf[len(add_buf) - 1 - back]:
                back += 1
            if back > 0:
                del add_buf[len(add_buf) - back :]
                matched_off -= back
                matched_len += back
            flush_add(next_old_start=matched_off)
            raw_ops.append(OP_COPY)
            raw_ops.extend(encode_uvarint(matched_off))
            raw_ops.extend(encode_uvarint(matched_len))
            last_old_end = matched_off + matched_len
            pos += matched_len - back
        else:
            # 无命中时按 16 字节推进到下一个候选点或写字面量
            step = min(16, new_len - pos)
            if step > 1 and pos + 32 < new_len:
                # 在小步内检查是否有锚点，避免跳过对齐边界
                hit_at = -1
                for j in range(1, step):
                    if pos + j + 32 <= new_len and new_data[pos + j : pos + j + 32] in index:
                        hit_at = j
                        break
                if hit_at > 0:
                    step = hit_at
            add_buf.extend(new_data[pos : pos + step])
            pos += step

    flush_add()
    raw_ops.append(OP_EOF)

    buf = io.BytesIO()
    with gzip.GzipFile(filename="", mode="wb", compresslevel=9, fileobj=buf, mtime=0) as gz:
        gz.write(raw_ops)
    return header + buf.getvalue()


def apply_patch_bytes(old_data: bytes, patch_data: bytes) -> bytes:
    if len(patch_data) < HEADER_SIZE:
        raise ValueError("patch truncated: header too short")
    magic, version, old_size, new_size, old_sha, new_sha = struct.unpack(HEADER_FMT, patch_data[:HEADER_SIZE])
    if magic != MAGIC or version != VERSION:
        raise ValueError(f"unsupported patch header: magic={magic!r} version={version}")
    if len(old_data) != old_size:
        raise ValueError(f"old size mismatch: actual={len(old_data)} expected={old_size}")
    if hashlib.sha256(old_data).digest() != old_sha:
        raise ValueError("old SHA-256 mismatch")

    out = bytearray()
    with gzip.GzipFile(fileobj=io.BytesIO(patch_data[HEADER_SIZE:]), mode="rb") as gz:
        while True:
            op_b = gz.read(1)
            if not op_b:
                raise EOFError("unexpected EOF before OP_EOF")
            op = op_b[0]
            if op == OP_EOF:
                break
            elif op == OP_COPY:
                off = decode_uvarint(gz)
                length = decode_uvarint(gz)
                if off + length > old_size:
                    raise ValueError(f"COPY out of bounds: off={off} len={length} old={old_size}")
                out.extend(old_data[off : off + length])
            elif op == OP_ADD:
                length = decode_uvarint(gz)
                chunk = gz.read(length)
                if len(chunk) != length:
                    raise EOFError("ADD truncated")
                out.extend(chunk)
            elif op == OP_DIFF:
                off = decode_uvarint(gz)
                length = decode_uvarint(gz)
                if off + length > old_size:
                    raise ValueError(f"DIFF out of bounds: off={off} len={length} old={old_size}")
                delta = gz.read(length)
                if len(delta) != length:
                    raise EOFError("DIFF truncated")
                out.extend(((old_data[off + i] + delta[i]) & 0xFF) for i in range(length))
            else:
                raise ValueError(f"unknown opcode: {op:#x}")

    if len(out) != new_size:
        raise ValueError(f"new size mismatch: actual={len(out)} expected={new_size}")
    if hashlib.sha256(out).digest() != new_sha:
        raise ValueError("new SHA-256 mismatch")
    return bytes(out)


def build_and_verify_patch(old_path: Path, new_path: Path, out_path: Path, block_size: int = 128, max_ratio: float = 0.0) -> dict:
    old_data = old_path.read_bytes()
    new_data = new_path.read_bytes()
    patch_data = generate_patch_bytes(old_data, new_data, block_size=block_size)

    # 强制端到端自校验：确保旧包 + 补丁能字节级无损还原出新包
    rebuilt = apply_patch_bytes(old_data, patch_data)
    if rebuilt != new_data:
        raise RuntimeError(f"patch self-verification mismatch for {old_path.name} -> {new_path.name}")

    ratio = len(patch_data) / max(1, len(new_data))
    entry = {
        "algorithm": "ygdp-v1",
        "base_name": old_path.name,
        "base_size": len(old_data),
        "base_sha256": hashlib.sha256(old_data).hexdigest(),
        "target_name": new_path.name,
        "target_size": len(new_data),
        "target_sha256": hashlib.sha256(new_data).hexdigest(),
        "patch_name": out_path.name,
        "patch_size": len(patch_data),
        "patch_sha256": hashlib.sha256(patch_data).hexdigest(),
        "ratio": round(ratio, 4),
        "emitted": True,
    }
    if max_ratio > 0 and ratio >= max_ratio:
        entry["emitted"] = False
        entry["skipped_reason"] = f"ratio {ratio:.1%} >= max_ratio {max_ratio:.0%}"
        return entry

    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_bytes(patch_data)
    return entry


def detect_android_abi(filename: str) -> str | None:
    lower = filename.lower()
    if not lower.endswith(".apk"):
        return None
    for abi in ("arm64-v8a", "armeabi-v7a", "x86_64", "universal"):
        if abi in lower:
            return abi
    m = re.match(r"app-([a-z0-9_-]+)-release\.apk$", lower)
    return m.group(1) if m else None


def run_batch_manifest(args: argparse.Namespace) -> int:
    from_dir = Path(args.from_dir)
    to_dir = Path(args.to_dir)
    out_dir = Path(args.out_dir)
    from_ver = args.from_version.lstrip("vV")
    to_ver = args.to_version.lstrip("vV")
    pairs: list[tuple[str, str, Path, Path, Path]] = []

    # 1. 匹配 Windows 单文件主程序 YunGet.exe（若伴生原生 DLL 发生变化或显式指定 --skip-windows，跳过单文件增量，避免旧端缺失新版 DLL）
    old_exe = from_dir / "YunGet.exe"
    new_exe = to_dir / "YunGet.exe"
    skip_windows_reason = "explicit --skip-windows" if getattr(args, "skip_windows", False) else ""
    if not skip_windows_reason and old_exe.is_file() and new_exe.is_file():
        import zipfile
        old_zips = sorted(from_dir.glob("*portable*.zip"))
        new_zips = sorted(to_dir.glob("*portable*.zip"))
        if old_zips and new_zips:
            def dll_digests(zp: Path) -> dict[str, str]:
                out_map: dict[str, str] = {}
                with zipfile.ZipFile(zp, "r") as zf:
                    for info in zf.infolist():
                        name = info.filename.rsplit("/", 1)[-1].lower()
                        if name.endswith(".dll"):
                            out_map[name] = hashlib.sha256(zf.read(info.filename)).hexdigest()
                return out_map
            old_dlls = dll_digests(old_zips[0])
            new_dlls = dll_digests(new_zips[0])
            changed = sorted(k for k in (set(old_dlls) | set(new_dlls)) if old_dlls.get(k) != new_dlls.get(k))
            if changed:
                skip_windows_reason = f"companion DLL changed ({', '.join(changed)}); full Windows package required"
    if skip_windows_reason:
        print(f"SKIPPED: [windows/x64] {skip_windows_reason}")
    elif old_exe.is_file() and new_exe.is_file():
        patch_name = f"YunGet-{from_ver}-to-{to_ver}-windows-x64.exe.ygdp"
        pairs.append(("windows", "x64", old_exe, new_exe, out_dir / patch_name))

    # 2. 按 ABI 自动配对 Android APK
    old_apks = {abi: p for p in sorted(from_dir.glob("*.apk")) if (abi := detect_android_abi(p.name))}
    new_apks = {abi: p for p in sorted(to_dir.glob("*.apk")) if (abi := detect_android_abi(p.name))}
    for abi, new_apk in sorted(new_apks.items()):
        old_apk = old_apks.get(abi)
        if old_apk:
            patch_name = f"app-{abi}-{from_ver}-to-{to_ver}.apk.ygdp"
            pairs.append(("android", abi, old_apk, new_apk, out_dir / patch_name))

    if not pairs:
        print("ERROR: no matching old/new binaries found in --from-dir and --to-dir", file=sys.stderr)
        return 2

    entries = []
    for platform, abi, old_p, new_p, out_p in pairs:
        info = build_and_verify_patch(old_p, new_p, out_p, block_size=args.block_size, max_ratio=args.max_ratio)
        info["platform"] = platform
        info["abi"] = abi
        entries.append(info)
        status = "EMITTED" if info["emitted"] else f"SKIPPED ({info['skipped_reason']})"
        print(f"{status}: [{platform}/{abi}] {out_p.name} ({info['patch_size']:,} B / {info['target_size']:,} B, {info['ratio']*100:.1f}%)")

    manifest_path = Path(args.manifest) if args.manifest else (out_dir / "delta-manifest.json")
    manifest_path.parent.mkdir(parents=True, exist_ok=True)
    manifest = {
        "schema": "yunget.delta-manifest.v1",
        "version": to_ver,
        "base_version": from_ver,
        "max_ratio": args.max_ratio,
        "entries": entries,
    }
    manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"MANIFEST: {manifest_path} ({len(entries)} entries)")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="生成并自校验 YunGet YGDP v1 二进制增量补丁（支持单文件与批量 Manifest）")
    parser.add_argument("--old", help="单文件模式：旧版包路径（APK 或 YunGet.exe）")
    parser.add_argument("--new", help="单文件模式：新版包路径（APK 或 YunGet.exe）")
    parser.add_argument("--out", help="单文件模式：输出补丁文件路径（.ygdp）")
    parser.add_argument("--from-dir", help="批量模式：旧版本产物目录")
    parser.add_argument("--to-dir", help="批量模式：新版本产物目录")
    parser.add_argument("--from-version", help="批量模式：旧版本号（如 2.8.5）")
    parser.add_argument("--to-version", help="批量模式：新版本号（如 2.8.6）")
    parser.add_argument("--out-dir", help="批量模式：补丁输出目录")
    parser.add_argument("--manifest", help="批量模式：输出 delta-manifest.json 路径（默认 <out-dir>/delta-manifest.json）")
    parser.add_argument("--max-ratio", type=float, default=0.80, help="批量模式最大体积占比阈值（默认 0.80，超出则跳过补丁走全量包）")
    parser.add_argument("--block-size", type=int, default=128, help="指纹索引块大小（默认 128 字节）")
    parser.add_argument("--skip-windows", action="store_true", help="跳过 Windows 单文件 .exe.ygdp 增量补丁（如原生 DLL 升级需走全量包）")
    args = parser.parse_args()

    if args.from_dir or args.to_dir:
        if not (args.from_dir and args.to_dir and args.from_version and args.to_version and args.out_dir):
            parser.error("批量模式需要同时提供 --from-dir --to-dir --from-version --to-version --out-dir")
        return run_batch_manifest(args)

    if not (args.old and args.new and args.out):
        parser.error("单文件模式需要提供 --old --new --out，或使用 --from-dir/--to-dir 批量模式")

    info = build_and_verify_patch(Path(args.old), Path(args.new), Path(args.out), block_size=args.block_size, max_ratio=0.0)
    print(f"OK: {info['patch_name']} ({info['patch_size']:,} B vs full {info['target_size']:,} B, {info['ratio']*100:.1f}%) sha256={info['patch_sha256']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
