package turbodl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// RepairOptions 描述大文件半成品差量修补参数（针对已有本地中断文件仅续传缺失字节）。
type RepairOptions struct {
	URL           string
	LocalPath     string
	Headers       map[string]string
	ProxyURL      string
	AllowLoopback bool // 仅用于本地单元测试，生产环境必须为 false
	OnProgress    func(RepairProgress)
}

// RepairProgress 为半成品修补过程中的阶段性进度快照。
type RepairProgress struct {
	Stage           string
	ValidBaseBytes  int64
	DownloadedBytes int64
	TotalBytes      int64
	SpeedBytesSec   uint64
	Message         string
}

// RepairResult 为半成品修补完成后的汇总统计。
type RepairResult struct {
	TotalBytes       int64
	ReusedBytes      int64
	RepairedBytes    int64
	StrippedZeroTail int64
	AlreadyComplete  bool
}

const (
	repairSampleBytes  int64 = 4096
	repairScanChunk          = 64 * 1024
	repairStreamBuf          = 256 * 1024
	repairMaxRedirects       = 10
)

// RepairPartialFile 校验本地已有半成品文件的头尾指纹，自动剔除预分配留下的末尾零洞，
// 并仅通过 HTTP Range 续传剩余缺失字节（原位写入，无需额外双倍磁盘空间）。
func RepairPartialFile(ctx context.Context, opts RepairOptions) (RepairResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rawURL := sanitizeCleanURL(opts.URL)
	if _, err := validateRepairURL(rawURL, opts.AllowLoopback); err != nil {
		return RepairResult{}, err
	}
	localPath := strings.TrimSpace(opts.LocalPath)
	if localPath == "" {
		return RepairResult{}, errors.New("本地半成品文件路径不能为空")
	}
	st, err := os.Stat(localPath)
	if err != nil {
		return RepairResult{}, fmt.Errorf("无法读取本地文件：%w", err)
	}
	if st.IsDir() {
		return RepairResult{}, errors.New("所选路径是文件夹而非文件")
	}
	localSize := st.Size()

	headers := make(map[string]string, len(opts.Headers))
	for k, v := range opts.Headers {
		if ck, cv, ok := sanitizeHeaderEntry(k, v); ok {
			headers[ck] = cv
		}
	}

	client, err := newRepairHTTPClient(opts.ProxyURL, opts.AllowLoopback, headers)
	if err != nil {
		return RepairResult{}, err
	}

	emit := func(p RepairProgress) {
		if opts.OnProgress != nil {
			opts.OnProgress(p)
		}
	}

	emit(RepairProgress{
		Stage:   "probing",
		Message: "正在探测远端文件大小与 Range 续传支持…",
	})

	remoteTotal, supportsRange, err := probeRemoteForRepair(ctx, client, rawURL, headers)
	if err != nil {
		return RepairResult{}, err
	}
	if !supportsRange || remoteTotal <= 0 {
		return RepairResult{}, errors.New("服务端不支持 Range 断点续传或未返回有效文件总大小，无法进行半成品差量修补")
	}
	if localSize > remoteTotal {
		return RepairResult{}, fmt.Errorf("本地文件大小 (%d 字节) 大于远端总大小 (%d 字节)，可能不是同一文件，已安全中止", localSize, remoteTotal)
	}

	f, err := os.OpenFile(localPath, os.O_RDWR, 0)
	if err != nil {
		return RepairResult{}, fmt.Errorf("无法以读写方式打开本地文件（请确认未被占用）：%w", err)
	}
	defer f.Close()

	emit(RepairProgress{
		Stage:      "verifying",
		TotalBytes: remoteTotal,
		Message:    "正在抽样比对本地已有数据的头部与断点末尾指纹…",
	})

	validLen := localSize
	var strippedZero int64

	if localSize > 0 {
		// 1. 先校验当前本地末尾指纹；若直接吻合则不需要倒扫零洞
		tailStart := localSize - repairSampleBytes
		if tailStart < 0 {
			tailStart = 0
		}
		localTail, err := readLocalRange(f, tailStart, localSize-tailStart)
		if err != nil {
			return RepairResult{}, fmt.Errorf("读取本地末尾样本失败：%w", err)
		}
		remoteTail, err := readRemoteRange(ctx, client, rawURL, headers, tailStart, localSize-1)
		if err != nil {
			return RepairResult{}, fmt.Errorf("读取远端末尾校验块失败：%w", err)
		}

		tailMatched := bytes.Equal(localTail, remoteTail)
		if !tailMatched {
			// 末尾不匹配：检查是否存在预分配/稀疏写入留下的尾部全零空洞
			nzEnd, scanErr := findLastNonZeroEnd(f, localSize)
			if scanErr != nil {
				return RepairResult{}, fmt.Errorf("扫描本地末尾空洞失败：%w", scanErr)
			}
			if nzEnd < localSize {
				strippedZero = localSize - nzEnd
				validLen = nzEnd
			}
		}

		// 2. 对有效区段 [0, validLen) 执行头部强制比对
		if validLen > 0 {
			headLen := validLen
			if headLen > repairSampleBytes {
				headLen = repairSampleBytes
			}
			localHead, err := readLocalRange(f, 0, headLen)
			if err != nil {
				return RepairResult{}, fmt.Errorf("读取本地头部样本失败：%w", err)
			}
			remoteHead, err := readRemoteRange(ctx, client, rawURL, headers, 0, headLen-1)
			if err != nil {
				return RepairResult{}, fmt.Errorf("读取远端头部校验块失败：%w", err)
			}
			if !bytes.Equal(localHead, remoteHead) {
				return RepairResult{}, errors.New("本地文件头部指纹与远端不一致，可能不是同一份文件或头部已损坏，已安全中止")
			}

			// 3. 若刚才剔除了零洞，再核验新断点处的末尾指纹，确保前段连续有效
			if !tailMatched {
				if strippedZero == 0 {
					return RepairResult{}, fmt.Errorf("本地文件末尾内容与远端不一致（偏移 %d），可能存在非连续分片或损坏，已安全中止", localSize)
				}
				newTailStart := validLen - repairSampleBytes
				if newTailStart < 0 {
					newTailStart = 0
				}
				newLocalTail, err := readLocalRange(f, newTailStart, validLen-newTailStart)
				if err != nil {
					return RepairResult{}, fmt.Errorf("读取有效断点样本失败：%w", err)
				}
				newRemoteTail, err := readRemoteRange(ctx, client, rawURL, headers, newTailStart, validLen-1)
				if err != nil {
					return RepairResult{}, fmt.Errorf("读取远端断点校验块失败：%w", err)
				}
				if !bytes.Equal(newLocalTail, newRemoteTail) {
					return RepairResult{}, fmt.Errorf("剔除末尾空洞后断点指纹仍与远端不一致（偏移 %d），本地半成品可能不是连续下载，已安全中止", validLen)
				}
			}
		}
	}

	if validLen == remoteTotal {
		emit(RepairProgress{
			Stage:          "done",
			ValidBaseBytes: remoteTotal,
			TotalBytes:     remoteTotal,
			Message:        "本地文件已完整且头尾指纹一致，无需补下",
		})
		return RepairResult{
			TotalBytes:      remoteTotal,
			ReusedBytes:     remoteTotal,
			RepairedBytes:   0,
			AlreadyComplete: true,
		}, nil
	}

	missingBytes := remoteTotal - validLen
	emit(RepairProgress{
		Stage:          "downloading",
		ValidBaseBytes: validLen,
		TotalBytes:     remoteTotal,
		Message:        fmt.Sprintf("指纹校验通过，复用本地已有字节，开始补下剩余 %d 字节…", missingBytes),
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return RepairResult{}, err
	}
	applyRepairHeaders(req, headers)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", validLen, remoteTotal-1))

	resp, err := client.Do(req)
	if err != nil {
		return RepairResult{}, fmt.Errorf("请求缺失分片失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		return RepairResult{}, fmt.Errorf("远端服务器未返回 206 Partial Content（实际 HTTP %d），已中止以保护本地半成品", resp.StatusCode)
	}
	crStart, _, ok := parseRepairContentRange(resp.Header.Get("Content-Range"))
	if !ok || crStart != validLen {
		return RepairResult{}, fmt.Errorf("远端 Content-Range 起始偏移异常（期望 %d，实际 %q），已中止以防覆盖错位", validLen, resp.Header.Get("Content-Range"))
	}

	if _, err := f.Seek(validLen, io.SeekStart); err != nil {
		return RepairResult{}, fmt.Errorf("定位本地文件写入偏移失败：%w", err)
	}

	buf := make([]byte, repairStreamBuf)
	var written int64
	lastTick := time.Now()
	var lastBytes int64

	for written < missingBytes {
		if err := ctx.Err(); err != nil {
			_ = f.Sync()
			return RepairResult{}, err
		}
		want := int64(len(buf))
		if rem := missingBytes - written; rem < want {
			want = rem
		}
		n, readErr := resp.Body.Read(buf[:want])
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Sync()
				return RepairResult{}, fmt.Errorf("写入本地文件失败：%w", wErr)
			}
			written += int64(n)
			now := time.Now()
			if dt := now.Sub(lastTick); dt >= 150*time.Millisecond {
				spd := uint64(float64(written-lastBytes) / dt.Seconds())
				lastTick = now
				lastBytes = written
				emit(RepairProgress{
					Stage:           "downloading",
					ValidBaseBytes:  validLen,
					DownloadedBytes: written,
					TotalBytes:      remoteTotal,
					SpeedBytesSec:   spd,
					Message:         "正在续传缺失字节…",
				})
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			_ = f.Sync()
			return RepairResult{}, fmt.Errorf("读取远端数据流中断：%w", readErr)
		}
	}

	if written != missingBytes {
		_ = f.Sync()
		return RepairResult{}, fmt.Errorf("远端连接提前结束（期望补下 %d 字节，实际写入 %d 字节），已保存当前进度，可再次点击继续修补", missingBytes, written)
	}
	if err := f.Truncate(remoteTotal); err != nil {
		return RepairResult{}, fmt.Errorf("校准目标文件长度失败：%w", err)
	}
	if err := f.Sync(); err != nil {
		return RepairResult{}, fmt.Errorf("刷盘失败：%w", err)
	}

	emit(RepairProgress{
		Stage:           "done",
		ValidBaseBytes:  validLen,
		DownloadedBytes: written,
		TotalBytes:      remoteTotal,
		Message:         "半成品差量修补完成",
	})
	return RepairResult{
		TotalBytes:       remoteTotal,
		ReusedBytes:      validLen,
		RepairedBytes:    written,
		StrippedZeroTail: strippedZero,
		AlreadyComplete:  false,
	}, nil
}

func validateRepairURL(rawURL string, allowLoopback bool) (*url.URL, error) {
	if rawURL == "" {
		return nil, errors.New("目标下载链接不能为空")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, errors.New("无效的下载链接")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("仅支持 http / https 下载链接")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil, errors.New("下载链接缺少有效主机名")
	}
	if !allowLoopback {
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return nil, fmt.Errorf("安全策略已拦截回环/内网地址：%s", host)
		}
		if ip := net.ParseIP(host); ip != nil && isBlockedRepairIP(ip) {
			return nil, fmt.Errorf("安全策略已拦截私有/保留 IP：%s", host)
		}
	}
	return u, nil
}

var blockedRepairCIDRs = func() []*net.IPNet {
	cidrs := []string{
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/128",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
		"ff00::/8",
		"2001:db8::/32",
	}
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, ipnet, err := net.ParseCIDR(c)
		if err == nil {
			out = append(out, ipnet)
		}
	}
	return out
}()

func isBlockedRepairIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	for _, n := range blockedRepairCIDRs {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func newRepairHTTPClient(proxyURL string, allowLoopback bool, baseHeaders map[string]string) (*http.Client, error) {
	dialer := &net.Dialer{
		Timeout:   20 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		DisableCompression:    true,
	}
	if trimmed := strings.TrimSpace(proxyURL); trimmed != "" {
		pu, err := url.Parse(trimmed)
		if err != nil {
			return nil, fmt.Errorf("代理地址无效：%w", err)
		}
		tr.Proxy = http.ProxyURL(pu)
	} else if !allowLoopback {
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ipa := range ips {
				if isBlockedRepairIP(ipa.IP) {
					return nil, fmt.Errorf("安全策略已拦截目标解析地址：%s -> %s", host, ipa.IP.String())
				}
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("域名未解析到有效 IP：%s", host)
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		}
	} else {
		tr.DialContext = dialer.DialContext
	}

	return &http.Client{
		Transport: tr,
		Timeout:   0,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= repairMaxRedirects {
				return errors.New("重定向次数过多")
			}
			if _, err := validateRepairURL(req.URL.String(), allowLoopback); err != nil {
				return err
			}
			prev := via[len(via)-1]
			if rng := prev.Header.Get("Range"); rng != "" {
				req.Header.Set("Range", rng)
			}
			for k, v := range baseHeaders {
				lk := strings.ToLower(k)
				if lk == "cookie" || lk == "authorization" {
					if sameRootHost(prev.URL.Hostname(), req.URL.Hostname()) {
						req.Header.Set(k, v)
					}
					continue
				}
				req.Header.Set(k, v)
			}
			if req.Header.Get("User-Agent") == "" {
				req.Header.Set("User-Agent", "YunGet/" + version.Current)
			}
			return nil
		},
	}, nil
}

func sameRootHost(a, b string) bool {
	a = strings.ToLower(strings.TrimSuffix(a, "."))
	b = strings.ToLower(strings.TrimSuffix(b, "."))
	if a == b {
		return true
	}
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	if len(pa) >= 2 && len(pb) >= 2 {
		return pa[len(pa)-1] == pb[len(pb)-1] && pa[len(pa)-2] == pb[len(pb)-2]
	}
	return false
}

func applyRepairHeaders(req *http.Request, headers map[string]string) {
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "YunGet/" + version.Current)
	}
}

func probeRemoteForRepair(ctx context.Context, client *http.Client, rawURL string, headers map[string]string) (int64, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, false, err
	}
	applyRepairHeaders(req, headers)
	req.Header.Set("Range", "bytes=0-0")

	resp, err := client.Do(req)
	if err != nil {
		return 0, false, fmt.Errorf("探测远端文件失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusPartialContent {
		_, total, ok := parseRepairContentRange(resp.Header.Get("Content-Range"))
		if ok && total > 0 {
			return total, true, nil
		}
		return 0, false, errors.New("远端 206 响应缺少有效的 Content-Range 总长度")
	}
	if resp.StatusCode == http.StatusOK {
		return resp.ContentLength, false, nil
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		return 0, false, errors.New("远端文件大小为 0 或不支持 Range 请求")
	}
	return 0, false, fmt.Errorf("探测远端文件返回 HTTP %d", resp.StatusCode)
}

func parseRepairContentRange(cr string) (start int64, total int64, ok bool) {
	cr = strings.TrimSpace(cr)
	if !strings.HasPrefix(strings.ToLower(cr), "bytes ") {
		return 0, 0, false
	}
	rest := strings.TrimSpace(cr[6:])
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return 0, 0, false
	}
	rangePart := strings.TrimSpace(rest[:slash])
	totalPart := strings.TrimSpace(rest[slash+1:])
	if totalPart == "*" {
		return 0, 0, false
	}
	t, err := strconv.ParseInt(totalPart, 10, 64)
	if err != nil || t <= 0 {
		return 0, 0, false
	}
	dash := strings.IndexByte(rangePart, '-')
	if dash <= 0 {
		return 0, 0, false
	}
	s, err := strconv.ParseInt(strings.TrimSpace(rangePart[:dash]), 10, 64)
	if err != nil || s < 0 {
		return 0, 0, false
	}
	return s, t, true
}

func readLocalRange(f *os.File, offset, length int64) ([]byte, error) {
	buf := make([]byte, length)
	n, err := f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if int64(n) != length {
		return nil, fmt.Errorf("本地读取不足：期望 %d 字节，实际 %d 字节", length, n)
	}
	return buf, nil
}

func readRemoteRange(ctx context.Context, client *http.Client, rawURL string, headers map[string]string, start, endInclusive int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	applyRepairHeaders(req, headers)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, endInclusive))

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		return nil, fmt.Errorf("校验块请求未返回 206（实际 HTTP %d）", resp.StatusCode)
	}
	want := endInclusive - start + 1
	buf := make([]byte, want)
	if _, err := io.ReadFull(resp.Body, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// findLastNonZeroEnd 从 limit 向前扫描，返回最后一个非零字节之后的偏移（全零文件返回 0）。
func findLastNonZeroEnd(f *os.File, limit int64) (int64, error) {
	buf := make([]byte, repairScanChunk)
	pos := limit
	for pos > 0 {
		chunk := int64(len(buf))
		if pos < chunk {
			chunk = pos
		}
		start := pos - chunk
		n, err := f.ReadAt(buf[:chunk], start)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		for i := n - 1; i >= 0; i-- {
			if buf[i] != 0 {
				return start + int64(i) + 1, nil
			}
		}
		pos = start
	}
	return 0, nil
}
