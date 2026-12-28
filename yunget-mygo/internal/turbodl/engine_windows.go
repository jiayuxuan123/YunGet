//go:build windows

package turbodl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// Windows 端纯 Go 零 CGO、零 JVM 绑定：通过 syscall.NewLazyDLL 直接调用 turbodl_engine.dll。
// 结构体布局逐字段严格对应 TurboDL/native/engine/include/turbodl/engine.h (x64 LP64/LLP64)。

type cEngineOptions struct {
	StructSize            uint32
	ABIVersion            uint32
	CheckpointDirectory   *byte
	MaxActiveTasks        uint32
	MaxTotalConnections   uint32
	BufferBudgetBytes     uint64
	Flags                 uint32
	Reserved              uint32
	GlobalSpeedLimitBytes uint64
}

type cHeader struct {
	Name  *byte
	Value *byte
}

type cNetworkOptions struct {
	StructSize    uint32
	ABIVersion    uint32
	Username      *byte
	Password      *byte
	Proxy         *byte
	CABundle      *byte
	SSHKnownHosts *byte
	SSHPublicKey  *byte
	SSHPrivateKey *byte
	DoHURL        *byte
	HTTPVersion   uint32
	Reserved      uint32
}

type cTransferPolicy struct {
	StructSize            uint32
	ABIVersion            uint32
	RetryCount            uint32
	MaxConnectionsPerHost uint32
	CooldownGroup         *byte
}

type cTaskOptions struct {
	StructSize           uint32
	ABIVersion           uint32
	URL                  *byte
	Destination          *byte
	StableKey            *byte
	ExpectedSHA256       *byte
	Headers              *cHeader
	HeaderCount          uint32
	Connections          uint32
	RequestWindowBytes   uint64
	ConnectTimeoutMs     uint32
	ReadTimeoutMs        uint32
	Network              *cNetworkOptions
	Policy               *cTransferPolicy
	Slice                uintptr
	MaximumResponseBytes uint64
	RepresentationID     *byte
	Mirrors              uintptr
	MirrorCount          uint32
	Reserved             uint32
	ExpectedSize         *int64
	TransferFlags        uint32
	Reserved2            uint32
}

type cSnapshot struct {
	StructSize         uint32
	ABIVersion         uint32
	TaskID             uint64
	Generation         uint64
	State              uint32
	Error              uint32
	DownloadedBytes    uint64
	DurableBytes       uint64
	WireBytes          uint64
	TotalBytes         int64
	RequestCount       uint64
	ActiveRequests     uint32
	PeakActiveRequests uint32
	HTTPStatus         uint32
	Reserved           uint32
	SHA256             [65]byte
	Message            [192]byte
}

type cEvent struct {
	StructSize uint32
	ABIVersion uint32
	Sequence   uint64
	Kind       uint32
	Reserved   uint32
	Snapshot   cSnapshot
}

type cSourceOptions struct {
	StructSize       uint32
	ABIVersion       uint32
	URL              *byte
	Headers          *cHeader
	HeaderCount      uint32
	Reserved         uint32
	RepresentationID *byte
}

type cTorrentOptions struct {
	StructSize          uint32
	ABIVersion          uint32
	TorrentFileOrMagnet *byte
	DestinationDir      *byte
	StableKey           *byte
	PeerLimit           uint32
	SeedSeconds         uint32
	SelectedFiles       *int32
	SelectedFileCount   uint32
	Reserved            uint32
}

type cMediaOptions struct {
	StructSize          uint32
	ABIVersion          uint32
	Transfer            *cTaskOptions
	Protocol            uint32
	ParallelSegments    uint32
	MaximumBandwidth    uint64
	MaximumSegmentBytes uint64
	AudioLanguage       *byte
	VideoRepresentation *byte
	AudioRepresentation *byte
	RecordingSeconds    uint32
	Reserved            uint32
}

type cTransferStats struct {
	StructSize        uint32
	ABIVersion        uint32
	ReusedBytes       uint64
	InvalidatedBytes  uint64
	TailHandoffs      uint64
	RangeBytes        uint64
	ConcurrencyTarget uint32
	Identity          uint32
}

type cHTTPMetrics struct {
	StructSize               uint32
	ABIVersion               uint32
	FinishedRequests         uint64
	NewConnections           uint64
	DNSMicrosSum             uint64
	ConnectMicrosSum         uint64
	TLSMicrosSum             uint64
	RequestFirstByteMicros   uint64
	TaskFirstByteMicros      uint64
	NegotiatedVersions       uint32
	ActiveStreams            uint32
	ActiveConnections        uint32
	PeakConnections          uint32
}

const fallbackTaskIDBit uint64 = 1 << 62

func isFallbackTaskID(taskID uint64) bool {
	return taskID&fallbackTaskIDBit != 0
}

func stripFallbackTaskID(taskID uint64) uint64 {
	return taskID &^ fallbackTaskIDBit
}

type cTaskPolicyUpdate struct {
	StructSize          uint32
	ABIVersion          uint32
	Mask                uint32
	Connections         uint32
	RequestWindowBytes  uint64
	TransferFlags       uint32
	HTTPVersion         uint32
	SpeedLimitBytes     uint64
	RetryDelayMs        uint32
	Reserved            uint32
}

type windowsNativeEngine struct {
	mu               sync.Mutex
	opts             EngineOptions
	dll              *syscall.DLL
	handle           uintptr
	abiVersion       *syscall.Proc
	create           *syscall.Proc
	destroy          *syscall.Proc
	setLimit         *syscall.Proc
	setTaskLimit     *syscall.Proc
	applyTaskPolicy  *syscall.Proc
	setMaxTasks      *syscall.Proc
	networkChanged   *syscall.Proc
	taskSubmit       *syscall.Proc
	taskControl      *syscall.Proc
	taskForget       *syscall.Proc
	taskQuery        *syscall.Proc
	taskStats        *syscall.Proc
	taskHTTPMetrics  *syscall.Proc
	taskReplace      *syscall.Proc
	torrentSubmit    *syscall.Proc
	mediaSubmit      *syscall.Proc
	enginePoll       *syscall.Proc
	caps             *syscall.Proc
	lastError        *syscall.Proc
	dllPath          string
	fallback         Engine
}

// Open 优先加载原生 turbodl_engine.dll（零 JVM、零 CGO），找不到 DLL 时优雅回退到内置纯 Go 引擎。
func Open(opts EngineOptions) (Engine, error) {
	eng, err := openWindowsNative(opts)
	if err == nil {
		return eng, nil
	}
	return newFallbackEngine(opts, fmt.Sprintf("原生 DLL 未加载（%v），已使用纯 Go HTTP 引擎", err)), nil
}

// OpenDLL 从指定路径加载同 ABI 外部引擎 DLL（用于引擎替换中枢的热插拔 .dll 替换）。
func OpenDLL(dllPath string, opts EngineOptions) (Engine, error) {
	if strings.TrimSpace(dllPath) == "" {
		return nil, errors.New("turbodl: empty dll path")
	}
	return openWindowsNativeFromPath(dllPath, opts)
}

func findWindowsDLL() (string, error) {
	candidates := []string{}
	if env := os.Getenv("TURBODL_ENGINE_DLL"); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "turbodl_engine.dll"),
			filepath.Join(dir, "native", "turbodl_engine.dll"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "turbodl_engine.dll"),
			filepath.Join(wd, "native", "windows-x86_64", "turbodl_engine.dll"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("turbodl_engine.dll not found")
}

func openWindowsNative(opts EngineOptions) (Engine, error) {
	dllPath, err := findWindowsDLL()
	if err != nil {
		return nil, err
	}
	return openWindowsNativeFromPath(dllPath, opts)
}

func openWindowsNativeFromPath(dllPath string, opts EngineOptions) (Engine, error) {
	// 仅在加载原生 DLL 期间将所在目录加入搜索路径（libcurl-x64.dll / libtorrent-rasterbar.dll / av*.dll 同目录），用后立即恢复。
	dllDir := filepath.Dir(dllPath)
	k32 := syscall.NewLazyDLL("kernel32.dll")
	if setDllDir := k32.NewProc("SetDllDirectoryW"); setDllDir.Find() == nil {
		if p, e := syscall.UTF16PtrFromString(dllDir); e == nil {
			_, _, _ = setDllDir.Call(uintptr(unsafe.Pointer(p)))
			defer func() {
				_, _, _ = setDllDir.Call(0)
			}()
		}
	}

	dll, err := syscall.LoadDLL(dllPath)
	if err != nil {
		return nil, err
	}
	find := func(name string) (*syscall.Proc, error) {
		return dll.FindProc(name)
	}
	abiProc, err := find("td_abi_version")
	if err != nil {
		_ = dll.Release()
		return nil, err
	}
	ver, _, _ := abiProc.Call()
	if uint32(ver) != ABIVersion {
		_ = dll.Release()
		return nil, fmt.Errorf("unexpected TurboDL ABI version: %d", ver)
	}

	e := &windowsNativeEngine{opts: opts, dll: dll, abiVersion: abiProc, dllPath: dllPath}
	if e.create, err = find("td_engine_create"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	if e.destroy, err = find("td_engine_destroy"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	if e.setLimit, err = find("td_engine_set_speed_limit"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	if e.taskSubmit, err = find("td_task_submit"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	if e.taskControl, err = find("td_task_control"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	if e.taskQuery, err = find("td_task_query"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	if e.enginePoll, err = find("td_engine_poll"); err != nil {
		_ = dll.Release()
		return nil, err
	}
	e.caps, _ = find("td_engine_capabilities")
	e.lastError, _ = find("td_last_error")
	e.taskForget, _ = find("td_task_forget")
	e.taskReplace, _ = find("td_task_replace_source")
	e.torrentSubmit, _ = find("td_torrent_submit")
	e.mediaSubmit, _ = find("td_media_submit")
	e.setTaskLimit, _ = find("td_task_set_speed_limit")
	e.applyTaskPolicy, _ = find("td_task_apply_policy")
	e.setMaxTasks, _ = find("td_engine_set_max_active_tasks")
	e.networkChanged, _ = find("td_engine_network_changed")
	e.taskStats, _ = find("td_task_transfer_stats")
	e.taskHTTPMetrics, _ = find("td_task_http_metrics")

	if opts.CheckpointDir != "" {
		_ = os.MkdirAll(opts.CheckpointDir, 0o755)
	}
	if opts.MaxActiveTasks == 0 {
		opts.MaxActiveTasks = 4
	}
	if opts.MaxActiveTasks > 64 {
		opts.MaxActiveTasks = 64
	}
	if opts.MaxTotalConnections == 0 {
		opts.MaxTotalConnections = 512
	}
	if opts.MaxTotalConnections > 4096 {
		opts.MaxTotalConnections = 4096
	}
	if opts.BufferBudgetBytes == 0 {
		opts.BufferBudgetBytes = 128 << 20
	}

	var cpBytes []byte
	var cpPtr *byte
	if opts.CheckpointDir != "" {
		cpBytes = append([]byte(opts.CheckpointDir), 0)
		cpPtr = &cpBytes[0]
	}
	var flags uint32
	if opts.AllowLoopback {
		flags = 1 // TD_TEST_ALLOW_LOOPBACK
	}

	cOpts := cEngineOptions{
		StructSize:            uint32(unsafe.Sizeof(cEngineOptions{})),
		ABIVersion:            ABIVersion,
		CheckpointDirectory:   cpPtr,
		MaxActiveTasks:        opts.MaxActiveTasks,
		MaxTotalConnections:   opts.MaxTotalConnections,
		BufferBudgetBytes:     opts.BufferBudgetBytes,
		Flags:                 flags,
		GlobalSpeedLimitBytes: opts.GlobalSpeedLimitBytes,
	}
	var handle uintptr
	rc, _, _ := e.create.Call(uintptr(unsafe.Pointer(&cOpts)), uintptr(unsafe.Pointer(&handle)))
	runtime.KeepAlive(cpBytes)
	runtime.KeepAlive(&cOpts)
	if int32(rc) != ResultOK || handle == 0 {
		detail := e.lastErrorDetail()
		_ = dll.Release()
		if detail != "" {
			return nil, fmt.Errorf("td_engine_create failed: rc=%d detail=%s", int32(rc), detail)
		}
		return nil, fmt.Errorf("td_engine_create failed: rc=%d", int32(rc))
	}
	e.handle = handle
	return e, nil
}

func (e *windowsNativeEngine) BackendName() string {
	return "TurboDL C++20 原生内核 (" + filepath.Base(e.dllPath) + ")"
}

func (e *windowsNativeEngine) NativeLoaded() bool { return true }

func (e *windowsNativeEngine) Capabilities() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.caps == nil || e.dll == nil {
		return "{}"
	}
	ptr, _, _ := e.caps.Call()
	if ptr == 0 {
		return "{}"
	}
	return readCStringPtr(ptr, 8192)
}

func buildCTaskOptions(opts TaskOptions, defaultConns uint32) (cTaskOptions, [][]byte, []cHeader, *cNetworkOptions, *cTransferPolicy) {
	cleanURL := sanitizeCleanURL(opts.URL)
	cleanDst := strings.TrimSpace(opts.Destination)
	if cleanDst != "" {
		if abs, err := filepath.Abs(cleanDst); err == nil {
			cleanDst = abs
		}
	}
	cleanKey := strings.TrimSpace(opts.StableKey)
	if cleanKey == "" {
		cleanKey = "ygm-default"
	}
	urlB := cstr(cleanURL)
	dstB := cstr(cleanDst)
	keyB := cstr(cleanKey)
	keepAlive := [][]byte{urlB, dstB, keyB}

	var shaPtr *byte
	if sha := sanitizeExpectedSHA256(opts.ExpectedSHA256); sha != "" {
		shaB := cstr(sha)
		keepAlive = append(keepAlive, shaB)
		shaPtr = &shaB[0]
	}

	var headers []cHeader
	for k, v := range opts.Headers {
		if len(headers) >= 64 {
			break
		}
		ck, cv, ok := sanitizeHeaderEntry(k, v)
		if !ok {
			continue
		}
		kb := cstr(ck)
		vb := cstr(cv)
		keepAlive = append(keepAlive, kb, vb)
		headers = append(headers, cHeader{Name: &kb[0], Value: &vb[0]})
	}
	var hdrPtr *cHeader
	if len(headers) > 0 {
		hdrPtr = &headers[0]
	}

	conns := normalizeConnections(opts.Connections, defaultConns)

	var netOpts *cNetworkOptions
	if opts.ProxyURL != "" || opts.DoHURL != "" || opts.HTTPVersion > 0 || opts.InsecureTLS ||
		opts.SFTPUsername != "" || opts.SFTPPassword != "" ||
		opts.SFTPKnownHosts != "" || opts.SFTPPublicKey != "" || opts.SFTPPrivateKey != "" {
		optPtr := func(s string) *byte {
			if strings.TrimSpace(s) == "" {
				return nil
			}
			b := cstr(strings.TrimSpace(s))
			keepAlive = append(keepAlive, b)
			return &b[0]
		}
		httpVer := opts.HTTPVersion
		if httpVer > 3 {
			httpVer = 0
		}
		var netFlags uint32
		if opts.InsecureTLS {
			netFlags |= NetInsecureTLS
		}
		n := cNetworkOptions{
			StructSize:    uint32(unsafe.Sizeof(cNetworkOptions{})),
			ABIVersion:    ABIVersion,
			Username:      optPtr(opts.SFTPUsername),
			Password:      optPtr(opts.SFTPPassword),
			Proxy:         optPtr(opts.ProxyURL),
			SSHKnownHosts: optPtr(opts.SFTPKnownHosts),
			SSHPublicKey:  optPtr(opts.SFTPPublicKey),
			SSHPrivateKey: optPtr(opts.SFTPPrivateKey),
			DoHURL:        optPtr(opts.DoHURL),
			HTTPVersion:   httpVer,
			Reserved:      netFlags,
		}
		netOpts = &n
	}

	var pol *cTransferPolicy
	if opts.CooldownGroup != "" || opts.RetryCount > 0 || opts.MaxConnectionsPerHost > 0 {
		var cgPtr *byte
		if opts.CooldownGroup != "" {
			cgb := cstr(opts.CooldownGroup)
			keepAlive = append(keepAlive, cgb)
			cgPtr = &cgb[0]
		}
		retry := opts.RetryCount
		if retry > 50 {
			retry = 50
		}
		hostCap := conns
		if opts.MaxConnectionsPerHost > 0 && opts.MaxConnectionsPerHost < hostCap {
			hostCap = opts.MaxConnectionsPerHost
		}
		p := cTransferPolicy{
			StructSize:            uint32(unsafe.Sizeof(cTransferPolicy{})),
			ABIVersion:            ABIVersion,
			RetryCount:            retry,
			MaxConnectionsPerHost: hostCap,
			CooldownGroup:         cgPtr,
		}
		pol = &p
	}

	cOpts := cTaskOptions{
		StructSize:         uint32(unsafe.Sizeof(cTaskOptions{})),
		ABIVersion:         ABIVersion,
		URL:                &urlB[0],
		Destination:        &dstB[0],
		StableKey:          &keyB[0],
		ExpectedSHA256:     shaPtr,
		Headers:            hdrPtr,
		HeaderCount:        uint32(len(headers)),
		Connections:        conns,
		RequestWindowBytes: normalizeWindowBytes(opts.RequestWindowBytes),
		ConnectTimeoutMs:   normalizeTimeoutMs(opts.ConnectTimeout),
		ReadTimeoutMs:      normalizeTimeoutMs(opts.ReadTimeout),
		Network:            netOpts,
		Policy:             pol,
		RepresentationID:   &keyB[0],
		TransferFlags:      opts.TransferFlags,
	}
	return cOpts, keepAlive, headers, netOpts, pol
}

func (e *windowsNativeEngine) lastErrorDetail() string {
	if e.lastError == nil || e.dll == nil {
		return ""
	}
	ptr, _, _ := e.lastError.Call()
	if ptr == 0 {
		return ""
	}
	return strings.TrimSpace(readCStringPtr(ptr, 1024))
}

func (e *windowsNativeEngine) getOrInitFallback() Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.fallback == nil {
		e.fallback = newFallbackEngine(e.opts, "TurboDL 原生内核内部异常，已自动回退纯 Go HTTP 引擎")
	}
	return e.fallback
}

func (e *windowsNativeEngine) getFallback() Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fallback
}

func normalizeSubmitDestination(raw string) string {
	clean := filepath.Clean(strings.TrimSpace(raw))
	if clean == "" || clean == "." {
		return ""
	}
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	return clean
}

func (e *windowsNativeEngine) submitWithRetryAndFallback(ctx context.Context, opts TaskOptions, nativeSubmit func(TaskOptions) (int32, uint64, string, uint32, uint32)) (uint64, error) {
	rc, taskID, detail, conns, hdrCount := nativeSubmit(opts)
	if rc == ResultOK {
		return taskID, nil
	}
	if rc == ResultInternal {
		normOpts := opts
		if normDst := normalizeSubmitDestination(opts.Destination); normDst != "" {
			normOpts.Destination = normDst
			_ = os.MkdirAll(filepath.Dir(normDst), 0o755)
		}
		rc, taskID, detail, conns, hdrCount = nativeSubmit(normOpts)
		if rc == ResultOK {
			return taskID, nil
		}
		if rc == ResultInternal {
			fb := e.getOrInitFallback()
			fbID, fbErr := fb.Submit(ctx, normOpts)
			if fbErr == nil {
				return fallbackTaskIDBit | fbID, nil
			}
			if detail != "" {
				return 0, fmt.Errorf("%s (td_task_submit rc=%d, conns=%d, hdrs=%d, dst=%q, detail=%s, fallback_err=%v)", ResultLabel(rc), rc, conns, hdrCount, filepath.Base(opts.Destination), detail, fbErr)
			}
			return 0, fmt.Errorf("%s (td_task_submit rc=%d, conns=%d, hdrs=%d, dst=%q, fallback_err=%v)", ResultLabel(rc), rc, conns, hdrCount, filepath.Base(opts.Destination), fbErr)
		}
	}
	if detail != "" {
		return 0, fmt.Errorf("%s (td_task_submit rc=%d, conns=%d, hdrs=%d, dst=%q, detail=%s)", ResultLabel(rc), rc, conns, hdrCount, filepath.Base(opts.Destination), detail)
	}
	return 0, fmt.Errorf("%s (td_task_submit rc=%d, conns=%d, hdrs=%d, dst=%q)", ResultLabel(rc), rc, conns, hdrCount, filepath.Base(opts.Destination))
}

func (e *windowsNativeEngine) Submit(ctx context.Context, opts TaskOptions) (uint64, error) {
	e.mu.Lock()
	if e.handle == 0 {
		e.mu.Unlock()
		return 0, errors.New("engine closed")
	}
	e.mu.Unlock()

	callNative := func(cur TaskOptions) (int32, uint64, string, uint32, uint32) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.handle == 0 {
			return ResultInternal, 0, "engine closed", 0, 0
		}
		cOpts, keepAlive, headers, netOpts, pol := buildCTaskOptions(cur, 16)
		var taskID uint64
		rc, _, _ := e.taskSubmit.Call(e.handle, uintptr(unsafe.Pointer(&cOpts)), uintptr(unsafe.Pointer(&taskID)))
		runtime.KeepAlive(keepAlive)
		runtime.KeepAlive(headers)
		runtime.KeepAlive(netOpts)
		runtime.KeepAlive(pol)
		runtime.KeepAlive(&cOpts)
		code := int32(rc)
		var detail string
		if code != ResultOK {
			detail = e.lastErrorDetail()
		}
		return code, taskID, detail, cOpts.Connections, cOpts.HeaderCount
	}
	return e.submitWithRetryAndFallback(ctx, opts, callNative)
}

func (e *windowsNativeEngine) SubmitMedia(_ context.Context, opts TaskOptions, protocol uint32, parallelSegments uint32) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return 0, errors.New("engine closed")
	}
	if e.mediaSubmit == nil {
		return 0, errors.New("td_media_submit unavailable in loaded DLL")
	}
	cTransfer, keepAlive, headers, netOpts, pol := buildCTaskOptions(opts, 8)
	if parallelSegments == 0 {
		parallelSegments = 4
	}
	if parallelSegments > 16 {
		parallelSegments = 16
	}
	if protocol > MediaDASH {
		protocol = MediaAuto
	}
	cMedia := cMediaOptions{
		StructSize:       uint32(unsafe.Sizeof(cMediaOptions{})),
		ABIVersion:       ABIVersion,
		Transfer:         &cTransfer,
		Protocol:         protocol,
		ParallelSegments: parallelSegments,
	}
	var taskID uint64
	rc, _, _ := e.mediaSubmit.Call(e.handle, uintptr(unsafe.Pointer(&cMedia)), uintptr(unsafe.Pointer(&taskID)))
	runtime.KeepAlive(keepAlive)
	runtime.KeepAlive(headers)
	runtime.KeepAlive(netOpts)
	runtime.KeepAlive(pol)
	runtime.KeepAlive(&cTransfer)
	runtime.KeepAlive(&cMedia)
	if int32(rc) != ResultOK {
		if detail := e.lastErrorDetail(); detail != "" {
			return 0, fmt.Errorf("td_media_submit failed: rc=%d detail=%s", int32(rc), detail)
		}
		return 0, fmt.Errorf("td_media_submit failed: rc=%d", int32(rc))
	}
	return taskID, nil
}

func (e *windowsNativeEngine) SubmitTorrent(_ context.Context, torrentOrMagnet, destDir, stableKey string, peerLimit uint32) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return 0, errors.New("engine closed")
	}
	if e.torrentSubmit == nil {
		return 0, errors.New("td_torrent_submit unavailable in loaded DLL")
	}
	if peerLimit == 0 {
		peerLimit = 64
	}
	if peerLimit > 256 {
		peerLimit = 256
	}
	uriB := cstr(torrentOrMagnet)
	dirB := cstr(destDir)
	keyB := cstr(stableKey)
	cTor := cTorrentOptions{
		StructSize:          uint32(unsafe.Sizeof(cTorrentOptions{})),
		ABIVersion:          ABIVersion,
		TorrentFileOrMagnet: &uriB[0],
		DestinationDir:      &dirB[0],
		StableKey:           &keyB[0],
		PeerLimit:           peerLimit,
	}
	var taskID uint64
	rc, _, _ := e.torrentSubmit.Call(e.handle, uintptr(unsafe.Pointer(&cTor)), uintptr(unsafe.Pointer(&taskID)))
	runtime.KeepAlive(uriB)
	runtime.KeepAlive(dirB)
	runtime.KeepAlive(keyB)
	runtime.KeepAlive(&cTor)
	if int32(rc) != ResultOK {
		if detail := e.lastErrorDetail(); detail != "" {
			return 0, fmt.Errorf("td_torrent_submit failed: rc=%d detail=%s", int32(rc), detail)
		}
		return 0, fmt.Errorf("td_torrent_submit failed: rc=%d", int32(rc))
	}
	return taskID, nil
}

func buildCSourceOptions(newURL string, headers map[string]string) (cSourceOptions, [][]byte, []cHeader, error) {
	cleanURL := sanitizeCleanURL(newURL)
	if cleanURL == "" {
		return cSourceOptions{}, nil, nil, errors.New("replace source: empty url")
	}
	urlB := cstr(cleanURL)
	keepAlive := [][]byte{urlB}
	var cHdrs []cHeader
	for k, v := range headers {
		if len(cHdrs) >= 64 {
			break
		}
		ck, cv, ok := sanitizeHeaderEntry(k, v)
		if !ok {
			continue
		}
		kb := cstr(ck)
		vb := cstr(cv)
		keepAlive = append(keepAlive, kb, vb)
		cHdrs = append(cHdrs, cHeader{Name: &kb[0], Value: &vb[0]})
	}
	var hdrPtr *cHeader
	if len(cHdrs) > 0 {
		hdrPtr = &cHdrs[0]
	}
	cSrc := cSourceOptions{
		StructSize:  uint32(unsafe.Sizeof(cSourceOptions{})),
		ABIVersion:  ABIVersion,
		URL:         &urlB[0],
		Headers:     hdrPtr,
		HeaderCount: uint32(len(cHdrs)),
	}
	return cSrc, keepAlive, cHdrs, nil
}

func (e *windowsNativeEngine) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return errors.New("fallback engine unavailable")
		}
		return fb.ReplaceSource(stripFallbackTaskID(taskID), newURL, headers)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return errors.New("engine closed")
	}
	if e.taskReplace == nil {
		return errors.New("td_task_replace_source unavailable in loaded DLL")
	}
	cSrc, keepAlive, cHdrs, err := buildCSourceOptions(newURL, headers)
	if err != nil {
		return err
	}
	rc, _, _ := e.taskReplace.Call(e.handle, uintptr(taskID), uintptr(unsafe.Pointer(&cSrc)))
	runtime.KeepAlive(keepAlive)
	runtime.KeepAlive(cHdrs)
	runtime.KeepAlive(&cSrc)
	if int32(rc) != ResultOK {
		if detail := e.lastErrorDetail(); detail != "" {
			return fmt.Errorf("td_task_replace_source failed: rc=%d detail=%s", int32(rc), detail)
		}
		return fmt.Errorf("td_task_replace_source failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) Control(taskID uint64, command uint32) error {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return errors.New("fallback engine unavailable")
		}
		return fb.Control(stripFallbackTaskID(taskID), command)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return errors.New("engine closed")
	}
	rc, _, _ := e.taskControl.Call(e.handle, uintptr(taskID), uintptr(command))
	if int32(rc) != ResultOK {
		if detail := e.lastErrorDetail(); detail != "" {
			return fmt.Errorf("td_task_control(%d) failed: rc=%d detail=%s", command, int32(rc), detail)
		}
		return fmt.Errorf("td_task_control(%d) failed: rc=%d", command, int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) Forget(taskID uint64) error {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return nil
		}
		return fb.Forget(stripFallbackTaskID(taskID))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.taskForget == nil || taskID == 0 {
		return nil
	}
	rc, _, _ := e.taskForget.Call(e.handle, uintptr(taskID))
	if int32(rc) != ResultOK && int32(rc) != ResultNotFound {
		return fmt.Errorf("td_task_forget failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) Query(taskID uint64) (Snapshot, error) {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return Snapshot{}, errors.New("fallback engine unavailable")
		}
		snap, err := fb.Query(stripFallbackTaskID(taskID))
		if err != nil {
			return Snapshot{}, err
		}
		snap.TaskID = taskID
		return snap, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return Snapshot{}, errors.New("engine closed")
	}
	var raw cSnapshot
	raw.StructSize = uint32(unsafe.Sizeof(cSnapshot{}))
	raw.ABIVersion = ABIVersion
	rc, _, _ := e.taskQuery.Call(e.handle, uintptr(taskID), uintptr(unsafe.Pointer(&raw)))
	if int32(rc) != ResultOK {
		return Snapshot{}, fmt.Errorf("td_task_query failed: rc=%d", int32(rc))
	}
	return convertSnapshot(raw), nil
}

func (e *windowsNativeEngine) Poll(maxEvents int) ([]Event, error) {
	if maxEvents <= 0 {
		maxEvents = 32
	}
	var out []Event
	e.mu.Lock()
	if e.handle != 0 && e.enginePoll != nil {
		buf := make([]cEvent, maxEvents)
		for i := range buf {
			buf[i].StructSize = uint32(unsafe.Sizeof(cEvent{}))
			buf[i].ABIVersion = ABIVersion
			buf[i].Snapshot.StructSize = uint32(unsafe.Sizeof(cSnapshot{}))
			buf[i].Snapshot.ABIVersion = ABIVersion
		}
		var count uint32
		rc, _, _ := e.enginePoll.Call(
			e.handle,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(uint32(maxEvents)),
			uintptr(unsafe.Pointer(&count)),
		)
		if int32(rc) != ResultOK {
			e.mu.Unlock()
			return nil, fmt.Errorf("td_engine_poll failed: rc=%d", int32(rc))
		}
		out = make([]Event, 0, count)
		for i := uint32(0); i < count && int(i) < len(buf); i++ {
			out = append(out, Event{
				Sequence: buf[i].Sequence,
				Kind:     buf[i].Kind,
				Snapshot: convertSnapshot(buf[i].Snapshot),
			})
		}
	}
	fb := e.fallback
	e.mu.Unlock()

	if fb != nil && len(out) < maxEvents {
		fbEvents, err := fb.Poll(maxEvents - len(out))
		if err == nil {
			for _, ev := range fbEvents {
				ev.Sequence |= fallbackTaskIDBit
				ev.Snapshot.TaskID |= fallbackTaskIDBit
				out = append(out, ev)
			}
		}
	}
	return out, nil
}

func (e *windowsNativeEngine) SetSpeedLimit(bytesPerSec uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 {
		return nil
	}
	rc, _, _ := e.setLimit.Call(e.handle, uintptr(bytesPerSec))
	if int32(rc) != ResultOK {
		return fmt.Errorf("td_engine_set_speed_limit failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) SetTaskSpeedLimit(taskID uint64, bytesPerSec uint64) error {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return nil
		}
		return fb.SetTaskSpeedLimit(stripFallbackTaskID(taskID), bytesPerSec)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.setTaskLimit == nil || taskID == 0 {
		return nil
	}
	rc, _, _ := e.setTaskLimit.Call(e.handle, uintptr(taskID), uintptr(bytesPerSec))
	if int32(rc) != ResultOK && int32(rc) != ResultNotFound {
		return fmt.Errorf("td_task_set_speed_limit failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) ApplyTaskPolicy(taskID uint64, update TaskPolicyUpdate) error {
	if update.Mask == 0 || taskID == 0 {
		return nil
	}
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return nil
		}
		return fb.ApplyTaskPolicy(stripFallbackTaskID(taskID), update)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.applyTaskPolicy == nil {
		// 兼容未包含 td_task_apply_policy 的旧版 DLL：至少落盘单任务限速
		if (update.Mask&PolicyMaskSpeedLimit) != 0 && e.setTaskLimit != nil {
			rc, _, _ := e.setTaskLimit.Call(e.handle, uintptr(taskID), uintptr(update.SpeedLimitBytes))
			if int32(rc) != ResultOK && int32(rc) != ResultNotFound {
				return fmt.Errorf("td_task_set_speed_limit fallback failed: rc=%d", int32(rc))
			}
		}
		return nil
	}
	cu := cTaskPolicyUpdate{
		StructSize:         uint32(unsafe.Sizeof(cTaskPolicyUpdate{})),
		ABIVersion:         ABIVersion,
		Mask:               update.Mask,
		Connections:        update.Connections,
		RequestWindowBytes: update.RequestWindowBytes,
		TransferFlags:      update.TransferFlags,
		HTTPVersion:        update.HTTPVersion,
		SpeedLimitBytes:    update.SpeedLimitBytes,
		RetryDelayMs:       update.RetryDelayMs,
	}
	rc, _, _ := e.applyTaskPolicy.Call(e.handle, uintptr(taskID), uintptr(unsafe.Pointer(&cu)))
	if int32(rc) != ResultOK && int32(rc) != ResultNotFound {
		return fmt.Errorf("td_task_apply_policy failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) SetMaxActiveTasks(maxTasks uint32) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.setMaxTasks == nil {
		return nil
	}
	if maxTasks < 1 {
		maxTasks = 1
	}
	if maxTasks > 64 {
		maxTasks = 64
	}
	rc, _, _ := e.setMaxTasks.Call(e.handle, uintptr(maxTasks))
	if int32(rc) != ResultOK {
		return fmt.Errorf("td_engine_set_max_active_tasks failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) NotifyNetworkChanged() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.networkChanged == nil {
		return nil
	}
	rc, _, _ := e.networkChanged.Call(e.handle)
	if int32(rc) != ResultOK {
		return fmt.Errorf("td_engine_network_changed failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *windowsNativeEngine) QueryTransferStats(taskID uint64) (TransferStats, error) {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return TransferStats{}, nil
		}
		return fb.QueryTransferStats(stripFallbackTaskID(taskID))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.taskStats == nil || taskID == 0 {
		return TransferStats{}, nil
	}
	st := cTransferStats{
		StructSize: uint32(unsafe.Sizeof(cTransferStats{})),
		ABIVersion: ABIVersion,
	}
	rc, _, _ := e.taskStats.Call(e.handle, uintptr(taskID), uintptr(unsafe.Pointer(&st)))
	if int32(rc) != ResultOK {
		return TransferStats{}, fmt.Errorf("td_task_transfer_stats failed: rc=%d", int32(rc))
	}
	return TransferStats{
		ReusedBytes:       st.ReusedBytes,
		InvalidatedBytes:  st.InvalidatedBytes,
		TailHandoffs:      st.TailHandoffs,
		RangeBytes:        st.RangeBytes,
		ConcurrencyTarget: st.ConcurrencyTarget,
		Identity:          st.Identity,
	}, nil
}

func (e *windowsNativeEngine) QueryHTTPMetrics(taskID uint64) (HTTPMetrics, error) {
	if isFallbackTaskID(taskID) {
		fb := e.getFallback()
		if fb == nil {
			return HTTPMetrics{}, nil
		}
		return fb.QueryHTTPMetrics(stripFallbackTaskID(taskID))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handle == 0 || e.taskHTTPMetrics == nil || taskID == 0 {
		return HTTPMetrics{}, nil
	}
	m := cHTTPMetrics{
		StructSize: uint32(unsafe.Sizeof(cHTTPMetrics{})),
		ABIVersion: ABIVersion,
	}
	rc, _, _ := e.taskHTTPMetrics.Call(e.handle, uintptr(taskID), uintptr(unsafe.Pointer(&m)))
	if int32(rc) != ResultOK {
		return HTTPMetrics{}, fmt.Errorf("td_task_http_metrics failed: rc=%d", int32(rc))
	}
	return HTTPMetrics{
		FinishedRequests:    m.FinishedRequests,
		NewConnections:      m.NewConnections,
		TaskFirstByteMicros: m.TaskFirstByteMicros,
		NegotiatedVersions:  m.NegotiatedVersions,
		ActiveStreams:       m.ActiveStreams,
		ActiveConnections:   m.ActiveConnections,
		PeakConnections:     m.PeakConnections,
	}, nil
}

func (e *windowsNativeEngine) Close() error {
	e.mu.Lock()
	fb := e.fallback
	e.fallback = nil
	if e.handle != 0 {
		_, _, _ = e.destroy.Call(e.handle)
		e.handle = 0
	}
	if e.dll != nil {
		_ = e.dll.Release()
		e.dll = nil
	}
	e.mu.Unlock()
	if fb != nil {
		_ = fb.Close()
	}
	return nil
}

func cstr(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}

func convertSnapshot(s cSnapshot) Snapshot {
	return Snapshot{
		TaskID:             s.TaskID,
		Generation:         s.Generation,
		State:              s.State,
		Error:              s.Error,
		DownloadedBytes:    s.DownloadedBytes,
		DurableBytes:       s.DurableBytes,
		WireBytes:          s.WireBytes,
		TotalBytes:         s.TotalBytes,
		RequestCount:       s.RequestCount,
		ActiveRequests:     s.ActiveRequests,
		PeakActiveRequests: s.PeakActiveRequests,
		HTTPStatus:         s.HTTPStatus,
		SHA256:             cArrayToString(s.SHA256[:]),
		Message:            cArrayToString(s.Message[:]),
	}
}

func cArrayToString(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		b = b[:idx]
	}
	return string(b)
}

func readCStringPtr(ptr uintptr, maxLen int) string {
	if ptr == 0 {
		return ""
	}
	slice := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), maxLen)
	return cArrayToString(slice)
}
