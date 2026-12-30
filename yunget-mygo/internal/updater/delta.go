package updater

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	ygdpMagic      = "YGDP"
	ygdpVersion    = uint32(1)
	ygdpHeaderSize = 88

	ygdpOpEOF  = byte(0x00)
	ygdpOpCopy = byte(0x01)
	ygdpOpAdd  = byte(0x02)
	ygdpOpDiff = byte(0x03)

	// InstallModeSingleExe 表示由差分补丁本地合成的完整新版 YunGet.exe，仅原子替换可执行文件并保留全部未变 DLL。
	InstallModeSingleExe = "single_exe"
)

// DeltaHeader 描述 YGDP v1 补丁头。
type DeltaHeader struct {
	Version   uint32
	OldSize   uint64
	NewSize   uint64
	OldSHA256 [32]byte
	NewSHA256 [32]byte
}

// SelectWindowsDeltaAsset 查找匹配「当前版本 → 目标版本」的 Windows YunGet.exe 增量补丁资产。
// 命名规范：YunGet-<fromVer>-to-<toVer>-windows-x64.exe.ygdp
// 当提供 fullAssetSize > 0 且补丁体积达到或超过全量包的 80% 时，自动放弃增量、走全量包。
func SelectWindowsDeltaAsset(rel ReleaseInfo, currentVersion string, fullAssetSize int64) *ReleaseAsset {
	cur := strings.ToLower(normalizeVersionString(currentVersion))
	target := strings.ToLower(normalizeVersionString(rel.Version))
	if target == "" {
		target = strings.ToLower(normalizeVersionString(rel.Tag))
	}
	if cur == "" || target == "" || cur == target {
		return nil
	}
	wantExact := fmt.Sprintf("yunget-%s-to-%s-windows-x64.exe.ygdp", cur, target)
	for _, a := range rel.Assets {
		if strings.EqualFold(strings.TrimSpace(a.Name), wantExact) {
			if fullAssetSize > 0 && a.Size > 0 && a.Size*100 >= fullAssetSize*80 {
				return nil
			}
			cp := a
			return &cp
		}
	}
	return nil
}

// ParseDeltaHeader 解析 YGDP v1 88 字节头。
func ParseDeltaHeader(r io.Reader) (DeltaHeader, error) {
	var hdr DeltaHeader
	var buf [ygdpHeaderSize]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return hdr, fmt.Errorf("读取补丁头失败: %w", err)
	}
	if string(buf[0:4]) != ygdpMagic {
		return hdr, fmt.Errorf("非法补丁魔数: %q", string(buf[0:4]))
	}
	hdr.Version = binary.LittleEndian.Uint32(buf[4:8])
	if hdr.Version != ygdpVersion {
		return hdr, fmt.Errorf("不支持的补丁版本: %d", hdr.Version)
	}
	hdr.OldSize = binary.LittleEndian.Uint64(buf[8:16])
	hdr.NewSize = binary.LittleEndian.Uint64(buf[16:24])
	copy(hdr.OldSHA256[:], buf[24:56])
	copy(hdr.NewSHA256[:], buf[56:88])
	return hdr, nil
}

// ApplyDeltaPatch 流式读取 oldPath 与 patchPath，合并输出到 outPath，并严格校验旧包与新包的体积和 SHA-256。
func ApplyDeltaPatch(oldPath, patchPath, outPath string) error {
	oldFile, err := os.Open(oldPath)
	if err != nil {
		return fmt.Errorf("打开本机旧包失败: %w", err)
	}
	defer oldFile.Close()

	oldInfo, err := oldFile.Stat()
	if err != nil {
		return fmt.Errorf("读取旧包信息失败: %w", err)
	}

	patchFile, err := os.Open(patchPath)
	if err != nil {
		return fmt.Errorf("打开补丁文件失败: %w", err)
	}
	defer patchFile.Close()

	hdr, err := ParseDeltaHeader(patchFile)
	if err != nil {
		return err
	}
	if uint64(oldInfo.Size()) != hdr.OldSize {
		return fmt.Errorf("检测到当前安装包与官方基线不同，已自动切换完整安装包更新（本地 %d B / 基线 %d B）", oldInfo.Size(), hdr.OldSize)
	}
	if hdr.NewSize > 512<<20 {
		return fmt.Errorf("目标新包体积异常过大: %d B", hdr.NewSize)
	}

	// 1. 校验本地旧包 SHA-256，防止旧包被改动或版本错配
	oldHasher := sha256.New()
	if _, err := io.Copy(oldHasher, oldFile); err != nil {
		return fmt.Errorf("校验旧包哈希失败: %w", err)
	}
	if !bytes.Equal(oldHasher.Sum(nil), hdr.OldSHA256[:]) {
		return errors.New("本地旧包 SHA-256 与补丁基线不一致")
	}

	// 2. 流式解压缩补丁操作流并合并写出新包
	gz, err := gzip.NewReader(patchFile)
	if err != nil {
		return fmt.Errorf("打开补丁压缩流失败: %w", err)
	}
	defer gz.Close()

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}
	tmpOut := outPath + ".merge.part"
	outFile, err := os.OpenFile(tmpOut, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("创建临时新包失败: %w", err)
	}
	cleanupTmp := true
	defer func() {
		_ = outFile.Close()
		if cleanupTmp {
			_ = os.Remove(tmpOut)
		}
	}()

	br := bufio.NewReaderSize(gz, 64*1024)
	newHasher := sha256.New()
	mw := io.MultiWriter(outFile, newHasher)
	buf := make([]byte, 64*1024)
	var written uint64

	for {
		op, err := br.ReadByte()
		if err != nil {
			return fmt.Errorf("补丁流提前结束: %w", err)
		}
		if op == ygdpOpEOF {
			break
		}
		switch op {
		case ygdpOpCopy:
			off, err := binary.ReadUvarint(br)
			if err != nil {
				return fmt.Errorf("读取 COPY 偏移失败: %w", err)
			}
			length, err := binary.ReadUvarint(br)
			if err != nil {
				return fmt.Errorf("读取 COPY 长度失败: %w", err)
			}
			if off > hdr.OldSize || length > hdr.OldSize-off {
				return fmt.Errorf("COPY 越界: off=%d len=%d old=%d", off, length, hdr.OldSize)
			}
			rem := length
			curOff := int64(off)
			for rem > 0 {
				chunk := uint64(len(buf))
				if rem < chunk {
					chunk = rem
				}
				n, rerr := oldFile.ReadAt(buf[:chunk], curOff)
				if rerr != nil && !(rerr == io.EOF && uint64(n) == chunk) {
					return fmt.Errorf("读取旧包分段失败: %w", rerr)
				}
				if _, werr := mw.Write(buf[:n]); werr != nil {
					return fmt.Errorf("写入新包分段失败: %w", werr)
				}
				curOff += int64(n)
				rem -= uint64(n)
				written += uint64(n)
			}

		case ygdpOpAdd:
			length, err := binary.ReadUvarint(br)
			if err != nil {
				return fmt.Errorf("读取 ADD 长度失败: %w", err)
			}
			if written+length > hdr.NewSize {
				return fmt.Errorf("ADD 越界: written=%d len=%d new=%d", written, length, hdr.NewSize)
			}
			if _, err := io.CopyN(mw, br, int64(length)); err != nil {
				return fmt.Errorf("写入 ADD 字面量失败: %w", err)
			}
			written += length

		case ygdpOpDiff:
			off, err := binary.ReadUvarint(br)
			if err != nil {
				return fmt.Errorf("读取 DIFF 偏移失败: %w", err)
			}
			length, err := binary.ReadUvarint(br)
			if err != nil {
				return fmt.Errorf("读取 DIFF 长度失败: %w", err)
			}
			if off > hdr.OldSize || length > hdr.OldSize-off {
				return fmt.Errorf("DIFF 越界: off=%d len=%d old=%d", off, length, hdr.OldSize)
			}
			deltaBuf := make([]byte, 64*1024)
			rem := length
			curOff := int64(off)
			for rem > 0 {
				chunk := uint64(len(buf))
				if rem < chunk {
					chunk = rem
				}
				if _, rerr := oldFile.ReadAt(buf[:chunk], curOff); rerr != nil {
					return fmt.Errorf("读取旧包 DIFF 分段失败: %w", rerr)
				}
				if _, rerr := io.ReadFull(br, deltaBuf[:chunk]); rerr != nil {
					return fmt.Errorf("读取补丁 DIFF 分段失败: %w", rerr)
				}
				for i := uint64(0); i < chunk; i++ {
					buf[i] = buf[i] + deltaBuf[i]
				}
				if _, werr := mw.Write(buf[:chunk]); werr != nil {
					return fmt.Errorf("写入 DIFF 结果失败: %w", werr)
				}
				curOff += int64(chunk)
				rem -= chunk
				written += chunk
			}

		default:
			return fmt.Errorf("未知补丁指令: 0x%02x", op)
		}
	}

	if written != hdr.NewSize {
		return fmt.Errorf("合并后新包体积不匹配: 实际 %d B, 期望 %d B", written, hdr.NewSize)
	}
	actualNewSHA := newHasher.Sum(nil)
	if !bytes.Equal(actualNewSHA, hdr.NewSHA256[:]) {
		return fmt.Errorf("合并后新包 SHA-256 校验失败: 实际 %s, 期望 %s",
			hex.EncodeToString(actualNewSHA), hex.EncodeToString(hdr.NewSHA256[:]))
	}
	if err := outFile.Sync(); err != nil {
		return fmt.Errorf("落盘新包失败: %w", err)
	}
	if err := outFile.Close(); err != nil {
		return fmt.Errorf("关闭新包失败: %w", err)
	}
	_ = os.Remove(outPath)
	if err := os.Rename(tmpOut, outPath); err != nil {
		return fmt.Errorf("移动合并新包失败: %w", err)
	}
	cleanupTmp = false
	return nil
}

// CreateDeltaPatch 纯 Go 生成 YGDP v1 补丁（主要用于单测及工具链复用）。
func CreateDeltaPatch(oldData, newData []byte) ([]byte, error) {
	oldSHA := sha256.Sum256(oldData)
	newSHA := sha256.Sum256(newData)

	var header [ygdpHeaderSize]byte
	copy(header[0:4], ygdpMagic)
	binary.LittleEndian.PutUint32(header[4:8], ygdpVersion)
	binary.LittleEndian.PutUint64(header[8:16], uint64(len(oldData)))
	binary.LittleEndian.PutUint64(header[16:24], uint64(len(newData)))
	copy(header[24:56], oldSHA[:])
	copy(header[56:88], newSHA[:])

	// 建立 32 字节指纹索引（步长 1024）
	const step = 1024
	idx := make(map[[32]byte][]int)
	for off := 0; off+32 <= len(oldData); off += step {
		var k [32]byte
		copy(k[:], oldData[off:off+32])
		if len(idx[k]) < 8 {
			idx[k] = append(idx[k], off)
		}
	}

	var ops bytes.Buffer
	var addBuf bytes.Buffer
	var varBuf [binary.MaxVarintLen64]byte
	flushAdd := func() {
		if addBuf.Len() == 0 {
			return
		}
		ops.WriteByte(ygdpOpAdd)
		n := binary.PutUvarint(varBuf[:], uint64(addBuf.Len()))
		ops.Write(varBuf[:n])
		ops.Write(addBuf.Bytes())
		addBuf.Reset()
	}

	pos := 0
	for pos < len(newData) {
		bestOff, bestLen := -1, 0
		if pos+32 <= len(newData) {
			var k [32]byte
			copy(k[:], newData[pos:pos+32])
			for _, cand := range idx[k] {
				if !bytes.Equal(oldData[cand:cand+32], newData[pos:pos+32]) {
					continue
				}
				ml := 32
				maxExt := len(oldData) - cand
				if rem := len(newData) - pos; rem < maxExt {
					maxExt = rem
				}
				for ml < maxExt && oldData[cand+ml] == newData[pos+ml] {
					ml++
				}
				if ml > bestLen {
					bestLen = ml
					bestOff = cand
				}
			}
		}
		if bestLen >= 48 {
			flushAdd()
			ops.WriteByte(ygdpOpCopy)
			n := binary.PutUvarint(varBuf[:], uint64(bestOff))
			ops.Write(varBuf[:n])
			n = binary.PutUvarint(varBuf[:], uint64(bestLen))
			ops.Write(varBuf[:n])
			pos += bestLen
		} else {
			addBuf.WriteByte(newData[pos])
			pos++
		}
	}
	flushAdd()
	ops.WriteByte(ygdpOpEOF)

	var out bytes.Buffer
	out.Write(header[:])
	gz, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gz.Write(ops.Bytes()); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// DownloadAndMergeDelta 优先下载增量补丁并与本机 oldExePath 合并为完整新版 YunGet.exe。
// 任意环节失败（网络/旧包不匹配/哈希校验失败）均返回错误，由调用方无缝回退全量包下载。
func DownloadAndMergeDelta(
	ctx context.Context,
	version string,
	deltaAsset ReleaseAsset,
	deltaURLs []string,
	oldExePath string,
	proxyURL string,
	wrapTransport func(http.RoundTripper) http.RoundTripper,
	onProgress func(DownloadProgress),
) (string, error) {
	patchPath, err := DownloadAndVerifyWithTransport(ctx, version, deltaAsset, deltaURLs, proxyURL, wrapTransport, onProgress)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(patchPath) }()

	if onProgress != nil {
		onProgress(DownloadProgress{
			Downloaded: deltaAsset.Size,
			Total:      deltaAsset.Size,
			Stage:      "正在读取旧包并合并增量补丁…",
		})
	}
	mergedExe := filepath.Join(filepath.Dir(patchPath), "YunGet-merged.exe")
	if err := ApplyDeltaPatch(oldExePath, patchPath, mergedExe); err != nil {
		return "", err
	}
	return mergedExe, nil
}
