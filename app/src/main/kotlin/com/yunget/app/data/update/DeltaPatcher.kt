package com.yunget.app.data.update

import android.content.Context
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.os.Build
import java.io.BufferedInputStream
import java.io.BufferedOutputStream
import java.io.ByteArrayOutputStream
import java.io.EOFException
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.IOException
import java.io.InputStream
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.MessageDigest
import java.util.zip.GZIPInputStream
import java.util.zip.GZIPOutputStream

/**
 * YunGet 跨端二进制增量补丁合并器（YGDP v1 格式，与 scripts/make_delta_patch.py 及 Windows Go 端字节级一致）。
 *
 * 硬约束保障：
 * 1. 基线旧包体积 + SHA-256 必须与补丁头完全一致，否则直接拒绝合并；
 * 2. 合并产物流式写出到临时文件并同步计算 SHA-256，体积或哈希任一不符立即删除；
 * 3. 安装前强制校验目标 APK 包名一致、versionCode 不降级、签名证书与本机已装版本完全一致；
 * 4. 任何步骤失败均不污染现有安装，由上层无缝回退全量 APK 下载。
 */
object DeltaPatcher {

    private val MAGIC = byteArrayOf('Y'.code.toByte(), 'G'.code.toByte(), 'D'.code.toByte(), 'P'.code.toByte())
    private const val VERSION = 1
    private const val HEADER_SIZE = 88
    private const val MAX_OUTPUT_BYTES = 512L * 1024L * 1024L

    private const val OP_EOF = 0x00
    private const val OP_COPY = 0x01
    private const val OP_ADD = 0x02
    private const val OP_DIFF = 0x03

    data class Header(
        val version: Int,
        val oldSize: Long,
        val newSize: Long,
        val oldSha256: ByteArray,
        val newSha256: ByteArray,
    ) {
        val oldSha256Hex: String get() = oldSha256.toHexLower()
        val newSha256Hex: String get() = newSha256.toHexLower()
    }

    /** 解析 YGDP v1 88 字节头 */
    fun parseHeader(input: InputStream): Header {
        val buf = ByteArray(HEADER_SIZE)
        readFully(input, buf, 0, HEADER_SIZE)
        for (i in 0 until 4) {
            if (buf[i] != MAGIC[i]) throw IOException("非法增量补丁魔数")
        }
        val bb = ByteBuffer.wrap(buf).order(ByteOrder.LITTLE_ENDIAN)
        bb.position(4)
        val version = bb.int
        if (version != VERSION) throw IOException("不支持的增量补丁版本: $version")
        val oldSize = bb.long
        val newSize = bb.long
        if (oldSize < 0 || newSize < 0 || newSize > MAX_OUTPUT_BYTES) {
            throw IOException("非法补丁文件体积: old=$oldSize new=$newSize")
        }
        val oldSha = ByteArray(32).also { bb.get(it) }
        val newSha = ByteArray(32).also { bb.get(it) }
        return Header(version, oldSize, newSize, oldSha, newSha)
    }

    /**
     * 流式读取本机旧包 [oldFile] 与补丁 [patchFile]，合并输出完整新包到 [outFile]。
     * 若传入 [expectedTargetSha256]，也会同时校验与补丁头及实际输出一致。
     */
    fun applyPatch(
        oldFile: File,
        patchFile: File,
        outFile: File,
        expectedTargetSha256: String? = null,
    ): String {
        if (!oldFile.isFile) throw IOException("本机旧包不存在: ${oldFile.absolutePath}")
        if (!patchFile.isFile) throw IOException("增量补丁不存在: ${patchFile.absolutePath}")

        val tmpOut = File(outFile.parentFile ?: oldFile.parentFile, "${outFile.name}.merge.part")
        tmpOut.parentFile?.mkdirs()

        try {
            FileInputStream(patchFile).use { patchIn ->
                val hdr = parseHeader(patchIn)
                val normalizedExpected = expectedTargetSha256?.trim()?.lowercase()?.takeIf { it.length == 64 }
                if (normalizedExpected != null && !hdr.newSha256Hex.equals(normalizedExpected, ignoreCase = true)) {
                    throw IOException("补丁目标哈希与发布清单不一致")
                }
                if (oldFile.length() != hdr.oldSize) {
                    throw IOException("当前已装安装包与云端发布基线不一致（可能是本地测试包或经二次签名），已自动切换全量更新")
                }
                val actualOldSha = sha256File(oldFile)
                if (!actualOldSha.contentEquals(hdr.oldSha256)) {
                    throw IOException("当前已装安装包与云端发布基线不一致（可能是本地测试包或经二次签名），已自动切换全量更新")
                }

                RandomAccessFile(oldFile, "r").use { raf ->
                    GZIPInputStream(BufferedInputStream(patchIn, 64 * 1024), 64 * 1024).use { gz ->
                        val br = BufferedInputStream(gz, 64 * 1024)
                        val newDigest = MessageDigest.getInstance("SHA-256")
                        val copyBuf = ByteArray(64 * 1024)
                        val deltaBuf = ByteArray(64 * 1024)
                        var written = 0L

                        BufferedOutputStream(FileOutputStream(tmpOut), 64 * 1024).use { out ->
                            while (true) {
                                val op = br.read()
                                if (op < 0) throw EOFException("增量补丁流提前结束")
                                if (op == OP_EOF) break
                                when (op) {
                                    OP_COPY -> {
                                        val off = readUvarint(br)
                                        val len = readUvarint(br)
                                        if (off < 0 || len < 0 || off > hdr.oldSize || len > hdr.oldSize - off) {
                                            throw IOException("COPY 越界: off=$off len=$len old=${hdr.oldSize}")
                                        }
                                        if (written + len > hdr.newSize) {
                                            throw IOException("COPY 超过目标体积")
                                        }
                                        var rem = len
                                        var cur = off
                                        while (rem > 0) {
                                            val chunk = minOf(rem, copyBuf.size.toLong()).toInt()
                                            raf.seek(cur)
                                            raf.readFully(copyBuf, 0, chunk)
                                            out.write(copyBuf, 0, chunk)
                                            newDigest.update(copyBuf, 0, chunk)
                                            cur += chunk
                                            rem -= chunk
                                            written += chunk
                                        }
                                    }

                                    OP_ADD -> {
                                        val len = readUvarint(br)
                                        if (len < 0 || written + len > hdr.newSize) {
                                            throw IOException("ADD 越界: written=$written len=$len new=${hdr.newSize}")
                                        }
                                        var rem = len
                                        while (rem > 0) {
                                            val chunk = minOf(rem, copyBuf.size.toLong()).toInt()
                                            readFully(br, copyBuf, 0, chunk)
                                            out.write(copyBuf, 0, chunk)
                                            newDigest.update(copyBuf, 0, chunk)
                                            rem -= chunk
                                            written += chunk
                                        }
                                    }

                                    OP_DIFF -> {
                                        val off = readUvarint(br)
                                        val len = readUvarint(br)
                                        if (off < 0 || len < 0 || off > hdr.oldSize || len > hdr.oldSize - off) {
                                            throw IOException("DIFF 越界: off=$off len=$len old=${hdr.oldSize}")
                                        }
                                        if (written + len > hdr.newSize) {
                                            throw IOException("DIFF 超过目标体积")
                                        }
                                        var rem = len
                                        var cur = off
                                        while (rem > 0) {
                                            val chunk = minOf(rem, copyBuf.size.toLong()).toInt()
                                            raf.seek(cur)
                                            raf.readFully(copyBuf, 0, chunk)
                                            readFully(br, deltaBuf, 0, chunk)
                                            for (i in 0 until chunk) {
                                                copyBuf[i] = ((copyBuf[i].toInt() + deltaBuf[i].toInt()) and 0xFF).toByte()
                                            }
                                            out.write(copyBuf, 0, chunk)
                                            newDigest.update(copyBuf, 0, chunk)
                                            cur += chunk
                                            rem -= chunk
                                            written += chunk
                                        }
                                    }

                                    else -> throw IOException("未知补丁指令: 0x${op.toString(16)}")
                                }
                            }
                            out.flush()
                        }

                        if (written != hdr.newSize) {
                            throw IOException("合并后体积不匹配: 实际=$written 期望=${hdr.newSize}")
                        }
                        val actualNewSha = newDigest.digest()
                        if (!actualNewSha.contentEquals(hdr.newSha256)) {
                            throw IOException("合并后新包 SHA-256 校验失败")
                        }
                        if (outFile.exists()) outFile.delete()
                        if (!tmpOut.renameTo(outFile)) {
                            tmpOut.copyTo(outFile, overwrite = true)
                            tmpOut.delete()
                        }
                        return actualNewSha.toHexLower()
                    }
                }
            }
        } catch (t: Throwable) {
            tmpOut.delete()
            throw t
        }
    }

    /**
     * 校验合成后的完整 APK 合法性：包名一致、versionCode 不低于当前已装版本、签名证书 SHA-256 与当前已装应用完全一致。
     */
    fun verifyMergedApkIdentity(
        context: Context,
        mergedApk: File,
        expectedSigningCertSha256: String? = null,
    ): Boolean {
        if (!mergedApk.isFile) return false
        return runCatching {
            val pm = context.packageManager
            val flags = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                PackageManager.GET_SIGNING_CERTIFICATES
            } else {
                @Suppress("DEPRECATION")
                PackageManager.GET_SIGNATURES
            }
            val currentInfo = pm.getPackageInfo(context.packageName, flags)
            val archiveInfo = pm.getPackageArchiveInfo(mergedApk.absolutePath, flags) ?: return@runCatching false

            if (archiveInfo.packageName != context.packageName) return@runCatching false
            val curCode = packageVersionCode(currentInfo)
            val newCode = packageVersionCode(archiveInfo)
            if (newCode < curCode) return@runCatching false

            val currentSigs = signingCertDigests(currentInfo)
            val archiveSigs = signingCertDigests(archiveInfo)
            if (currentSigs.isEmpty() || archiveSigs.isEmpty()) return@runCatching false
            if (currentSigs != archiveSigs) return@runCatching false

            val expectedCert = expectedSigningCertSha256?.trim()?.lowercase()?.takeIf { it.length == 64 }
            if (expectedCert != null && expectedCert !in archiveSigs) return@runCatching false
            true
        }.getOrDefault(false)
    }

    private fun packageVersionCode(info: PackageInfo): Long =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) info.longVersionCode
        else @Suppress("DEPRECATION") info.versionCode.toLong()

    private fun signingCertDigests(info: PackageInfo): Set<String> {
        val rawSigs = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            val si = info.signingInfo ?: return emptySet()
            if (si.hasMultipleSigners()) si.apkContentsSigners else si.signingCertificateHistory
        } else {
            @Suppress("DEPRECATION")
            info.signatures
        } ?: return emptySet()
        return rawSigs.map { sig ->
            MessageDigest.getInstance("SHA-256").digest(sig.toByteArray()).toHexLower()
        }.toSet()
    }

    /** 仅供单元测试与本地工具构造合法 YGDP v1 补丁 */
    internal fun createPatchBytes(oldData: ByteArray, newData: ByteArray): ByteArray {
        val oldSha = MessageDigest.getInstance("SHA-256").digest(oldData)
        val newSha = MessageDigest.getInstance("SHA-256").digest(newData)

        val header = ByteBuffer.allocate(HEADER_SIZE).order(ByteOrder.LITTLE_ENDIAN).apply {
            put(MAGIC)
            putInt(VERSION)
            putLong(oldData.size.toLong())
            putLong(newData.size.toLong())
            put(oldSha)
            put(newSha)
        }.array()

        val index = HashMap<Long, MutableList<Int>>()
        val step = 1024
        var off = 0
        while (off + 32 <= oldData.size) {
            val h = hash32(oldData, off)
            val bucket = index.getOrPut(h) { ArrayList(4) }
            if (bucket.size < 8) bucket.add(off)
            off += step
        }

        val ops = ByteArrayOutputStream()
        val addBuf = ByteArrayOutputStream()
        fun flushAdd() {
            if (addBuf.size() == 0) return
            val bytes = addBuf.toByteArray()
            ops.write(OP_ADD)
            writeUvarint(ops, bytes.size.toLong())
            ops.write(bytes)
            addBuf.reset()
        }

        var pos = 0
        while (pos < newData.size) {
            var bestOff = -1
            var bestLen = 0
            if (pos + 32 <= newData.size) {
                val cands = index[hash32(newData, pos)]
                if (cands != null) {
                    for (cand in cands) {
                        var ml = 0
                        val maxExt = minOf(oldData.size - cand, newData.size - pos)
                        while (ml < maxExt && oldData[cand + ml] == newData[pos + ml]) ml++
                        if (ml > bestLen) {
                            bestLen = ml
                            bestOff = cand
                        }
                    }
                }
            }
            if (bestLen >= 48) {
                flushAdd()
                ops.write(OP_COPY)
                writeUvarint(ops, bestOff.toLong())
                writeUvarint(ops, bestLen.toLong())
                pos += bestLen
            } else {
                addBuf.write(newData[pos].toInt() and 0xFF)
                pos++
            }
        }
        flushAdd()
        ops.write(OP_EOF)

        val out = ByteArrayOutputStream()
        out.write(header)
        GZIPOutputStream(out).use { gz -> gz.write(ops.toByteArray()) }
        return out.toByteArray()
    }

    private fun hash32(data: ByteArray, offset: Int): Long {
        var h = -3750763034362895579L // FNV-1a 64-bit offset basis
        for (i in 0 until 32) {
            h = h xor (data[offset + i].toLong() and 0xFFL)
            h *= 1099511628211L
        }
        return h
    }

    private fun writeUvarint(out: ByteArrayOutputStream, value: Long) {
        var v = value
        while (v >= 0x80L) {
            out.write(((v and 0x7FL) or 0x80L).toInt())
            v = v ushr 7
        }
        out.write(v.toInt())
    }

    private fun readUvarint(input: InputStream): Long {
        var shift = 0
        var result = 0L
        while (true) {
            val b = input.read()
            if (b < 0) throw EOFException("uvarint 读取提前结束")
            result = result or ((b.toLong() and 0x7FL) shl shift)
            if ((b and 0x80) == 0) return result
            shift += 7
            if (shift > 63) throw IOException("uvarint 溢出")
        }
    }

    private fun readFully(input: InputStream, buf: ByteArray, off: Int, len: Int) {
        var total = 0
        while (total < len) {
            val n = input.read(buf, off + total, len - total)
            if (n < 0) throw EOFException("流提前结束: expected=$len actual=$total")
            total += n
        }
    }

    private fun sha256File(file: File): ByteArray {
        val md = MessageDigest.getInstance("SHA-256")
        val buf = ByteArray(64 * 1024)
        FileInputStream(file).use { fis ->
            while (true) {
                val n = fis.read(buf)
                if (n < 0) break
                if (n > 0) md.update(buf, 0, n)
            }
        }
        return md.digest()
    }

    private fun ByteArray.toHexLower(): String = joinToString("") { "%02x".format(it) }
}
