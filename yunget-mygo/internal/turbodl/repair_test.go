package turbodl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func makeDeterministicPayload(size int) []byte {
	out := make([]byte, size)
	for i := range out {
		v := byte((i*31 + 17) % 251)
		if v == 0 {
			v = 1
		}
		out[i] = v
	}
	return out
}

func newRangeTestServer(t *testing.T, data []byte, ignoreRange bool) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var bytesServed atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if ignoreRange || rng == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
			n, _ := w.Write(data)
			bytesServed.Add(int64(n))
			return
		}
		spec := strings.TrimPrefix(rng, "bytes=")
		parts := strings.SplitN(spec, "-", 2)
		start, err1 := strconv.ParseInt(parts[0], 10, 64)
		end, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil || start < 0 || end >= int64(len(data)) || start > end {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		slice := data[start : end+1]
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.Header().Set("Content-Length", strconv.Itoa(len(slice)))
		w.WriteHeader(http.StatusPartialContent)
		n, _ := w.Write(slice)
		bytesServed.Add(int64(n))
	}))
	t.Cleanup(srv.Close)
	return srv, &bytesServed
}

func TestRepairPartialFile_TruncatedPrefixOnlyDownloadsMissingTail(t *testing.T) {
	payload := makeDeterministicPayload(128 * 1024)
	srv, served := newRangeTestServer(t, payload, false)

	localPath := filepath.Join(t.TempDir(), "archive.iso.part")
	prefixLen := 48 * 1024
	if err := os.WriteFile(localPath, payload[:prefixLen], 0o644); err != nil {
		t.Fatalf("write partial: %v", err)
	}

	res, err := RepairPartialFile(context.Background(), RepairOptions{
		URL:           srv.URL + "/archive.iso",
		LocalPath:     localPath,
		AllowLoopback: true,
	})
	if err != nil {
		t.Fatalf("RepairPartialFile failed: %v", err)
	}
	if res.AlreadyComplete {
		t.Fatalf("expected repair, got AlreadyComplete")
	}
	if res.ReusedBytes != int64(prefixLen) || res.RepairedBytes != int64(len(payload)-prefixLen) {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatalf("read repaired: %v", err)
	}
	if sha256.Sum256(got) != sha256.Sum256(payload) {
		t.Fatalf("repaired file hash mismatch")
	}
	// 仅应传输 1B 探测 + 2*4KB 校验块 + 80KB 缺失尾部，远小于整文件 128KB
	if served.Load() >= int64(len(payload)) {
		t.Fatalf("expected partial transfer < full size, served=%d total=%d", served.Load(), len(payload))
	}
}

func TestRepairPartialFile_StripsZeroPaddedPreallocatedTail(t *testing.T) {
	payload := makeDeterministicPayload(96 * 1024)
	srv, _ := newRangeTestServer(t, payload, false)

	// 模拟预分配了整文件大小但只写到 30 KiB，后半段全为 0x00 的半成品
	partial := make([]byte, len(payload))
	writtenPrefix := 30 * 1024
	copy(partial[:writtenPrefix], payload[:writtenPrefix])

	localPath := filepath.Join(t.TempDir(), "prealloc.bin")
	if err := os.WriteFile(localPath, partial, 0o644); err != nil {
		t.Fatalf("write prealloc: %v", err)
	}

	res, err := RepairPartialFile(context.Background(), RepairOptions{
		URL:           srv.URL + "/prealloc.bin",
		LocalPath:     localPath,
		AllowLoopback: true,
	})
	if err != nil {
		t.Fatalf("RepairPartialFile failed: %v", err)
	}
	if res.ReusedBytes != int64(writtenPrefix) {
		t.Fatalf("expected ReusedBytes=%d, got %d", writtenPrefix, res.ReusedBytes)
	}
	if res.StrippedZeroTail != int64(len(payload)-writtenPrefix) {
		t.Fatalf("expected StrippedZeroTail=%d, got %d", len(payload)-writtenPrefix, res.StrippedZeroTail)
	}
	got, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatalf("read repaired: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("repaired preallocated file does not match remote payload")
	}
}

func TestRepairPartialFile_AlreadyCompleteWithTrailingZeros(t *testing.T) {
	payload := makeDeterministicPayload(32 * 1024)
	// 真实文件本身以 8 KiB 零字节结尾（例如 tar 归档）
	for i := len(payload) - 8192; i < len(payload); i++ {
		payload[i] = 0
	}
	srv, served := newRangeTestServer(t, payload, false)

	localPath := filepath.Join(t.TempDir(), "complete.tar")
	if err := os.WriteFile(localPath, payload, 0o644); err != nil {
		t.Fatalf("write complete: %v", err)
	}

	res, err := RepairPartialFile(context.Background(), RepairOptions{
		URL:           srv.URL + "/complete.tar",
		LocalPath:     localPath,
		AllowLoopback: true,
	})
	if err != nil {
		t.Fatalf("RepairPartialFile failed: %v", err)
	}
	if !res.AlreadyComplete || res.RepairedBytes != 0 || res.ReusedBytes != int64(len(payload)) {
		t.Fatalf("expected AlreadyComplete with 0 repaired bytes, got %+v", res)
	}
	if served.Load() > 9000 {
		t.Fatalf("expected only tiny probe+sample transfer, served=%d", served.Load())
	}
}

func TestRepairPartialFile_RejectsMismatchedHeadWithoutModifyingLocal(t *testing.T) {
	payload := makeDeterministicPayload(40 * 1024)
	srv, _ := newRangeTestServer(t, payload, false)

	wrong := make([]byte, 16*1024)
	for i := range wrong {
		wrong[i] = 0xAA
	}
	localPath := filepath.Join(t.TempDir(), "wrong.bin")
	if err := os.WriteFile(localPath, wrong, 0o644); err != nil {
		t.Fatalf("write wrong: %v", err)
	}

	_, err := RepairPartialFile(context.Background(), RepairOptions{
		URL:           srv.URL + "/file.bin",
		LocalPath:     localPath,
		AllowLoopback: true,
	})
	if err == nil || !strings.Contains(err.Error(), "头部") {
		t.Fatalf("expected head mismatch error, got: %v", err)
	}
	after, _ := os.ReadFile(localPath)
	if !bytes.Equal(after, wrong) {
		t.Fatalf("local file should not be modified on safety abort")
	}
}

func TestRepairPartialFile_RejectsNoRangeServerAndLoopbackGuard(t *testing.T) {
	payload := makeDeterministicPayload(16 * 1024)
	srv, _ := newRangeTestServer(t, payload, true)

	localPath := filepath.Join(t.TempDir(), "half.bin")
	_ = os.WriteFile(localPath, payload[:4096], 0o644)

	// 1. 默认开启出站回环拦截
	if _, err := RepairPartialFile(context.Background(), RepairOptions{
		URL:       srv.URL + "/half.bin",
		LocalPath: localPath,
	}); err == nil || !strings.Contains(err.Error(), "安全策略") {
		t.Fatalf("expected loopback guard error, got: %v", err)
	}

	// 2. 服务端忽略 Range 时安全中止
	if _, err := RepairPartialFile(context.Background(), RepairOptions{
		URL:           srv.URL + "/half.bin",
		LocalPath:     localPath,
		AllowLoopback: true,
	}); err == nil || !strings.Contains(err.Error(), "Range") {
		t.Fatalf("expected range unsupported error, got: %v", err)
	}
}
