//go:build android

package turbodl

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define TD_ABI_VERSION 1u

typedef struct td_engine td_engine;
typedef uint64_t td_task_id;

typedef struct td_engine_options {
    uint32_t struct_size;
    uint32_t abi_version;
    const char* checkpoint_directory;
    uint32_t max_active_tasks;
    uint32_t max_total_connections;
    uint64_t buffer_budget_bytes;
    uint32_t flags;
    uint32_t reserved;
    uint64_t global_speed_limit_bytes_per_second;
} td_engine_options;

typedef struct td_header {
    const char* name;
    const char* value;
} td_header;

typedef struct td_network_options {
    uint32_t struct_size;
    uint32_t abi_version;
    const char* username;
    const char* password;
    const char* proxy;
    const char* ca_bundle;
    const char* ssh_known_hosts;
    const char* ssh_public_key;
    const char* ssh_private_key;
    const char* doh_url;
    uint32_t http_version;
    uint32_t reserved;
} td_network_options;

typedef struct td_transfer_policy {
    uint32_t struct_size;
    uint32_t abi_version;
    uint32_t retry_count;
    uint32_t max_connections_per_host;
    const char* cooldown_group;
} td_transfer_policy;

typedef struct td_source_options {
    uint32_t struct_size;
    uint32_t abi_version;
    const char* url;
    const td_header* headers;
    uint32_t header_count;
    uint32_t reserved;
    const char* representation_id;
} td_source_options;

typedef struct td_task_options {
    uint32_t struct_size;
    uint32_t abi_version;
    const char* url;
    const char* destination;
    const char* stable_key;
    const char* expected_sha256;
    const td_header* headers;
    uint32_t header_count;
    uint32_t connections;
    uint64_t request_window_bytes;
    uint32_t connect_timeout_ms;
    uint32_t read_timeout_ms;
    const td_network_options* network;
    const td_transfer_policy* policy;
    const void* slice;
    uint64_t maximum_response_bytes;
    const char* representation_id;
    const td_source_options* mirrors;
    uint32_t mirror_count;
    uint32_t reserved;
    const int64_t* expected_size;
    uint32_t transfer_flags;
    uint32_t reserved2;
} td_task_options;

typedef struct td_torrent_options {
    uint32_t struct_size;
    uint32_t abi_version;
    const char* torrent_file_or_magnet;
    const char* destination_directory;
    const char* stable_key;
    uint32_t peer_limit;
    uint32_t seed_seconds;
    const int32_t* selected_files;
    uint32_t selected_file_count;
    uint32_t reserved;
} td_torrent_options;

typedef struct td_media_options {
    uint32_t struct_size;
    uint32_t abi_version;
    const td_task_options* transfer;
    uint32_t protocol;
    uint32_t parallel_segments;
    uint64_t maximum_bandwidth;
    uint64_t maximum_segment_bytes;
    const char* audio_language;
    const char* video_representation;
    const char* audio_representation;
    uint32_t recording_seconds;
    uint32_t reserved;
} td_media_options;

typedef struct td_snapshot {
    uint32_t struct_size;
    uint32_t abi_version;
    td_task_id task_id;
    uint64_t generation;
    uint32_t state;
    uint32_t error;
    uint64_t downloaded_bytes;
    uint64_t durable_bytes;
    uint64_t wire_bytes;
    int64_t total_bytes;
    uint64_t request_count;
    uint32_t active_requests;
    uint32_t peak_active_requests;
    uint32_t http_status;
    uint32_t reserved;
    char sha256[65];
    char message[192];
} td_snapshot;

typedef struct td_event {
    uint32_t struct_size;
    uint32_t abi_version;
    uint64_t sequence;
    uint32_t kind;
    uint32_t reserved;
    td_snapshot snapshot;
} td_event;

typedef uint32_t (*fn_td_abi_version)(void);
typedef int32_t (*fn_td_engine_create)(const td_engine_options*, td_engine**);
typedef int32_t (*fn_td_engine_destroy)(td_engine*);
typedef int32_t (*fn_td_engine_set_speed_limit)(td_engine*, uint64_t);
typedef int32_t (*fn_td_task_submit)(td_engine*, const td_task_options*, td_task_id*);
typedef int32_t (*fn_td_task_control)(td_engine*, td_task_id, uint32_t);
typedef int32_t (*fn_td_task_forget)(td_engine*, td_task_id);
typedef int32_t (*fn_td_task_replace_source)(td_engine*, td_task_id, const td_source_options*);
typedef int32_t (*fn_td_torrent_submit)(td_engine*, const td_torrent_options*, td_task_id*);
typedef int32_t (*fn_td_media_submit)(td_engine*, const td_media_options*, td_task_id*);
typedef int32_t (*fn_td_task_query)(td_engine*, td_task_id, td_snapshot*);
typedef int32_t (*fn_td_engine_poll)(td_engine*, td_event*, uint32_t, uint32_t*);
typedef const char* (*fn_td_engine_capabilities)(void);

typedef struct td_android_bridge {
    void* lib;
    td_engine* eng;
    fn_td_abi_version abi_version;
    fn_td_engine_create engine_create;
    fn_td_engine_destroy engine_destroy;
    fn_td_engine_set_speed_limit set_speed_limit;
    fn_td_task_submit task_submit;
    fn_td_task_control task_control;
    fn_td_task_forget task_forget;
    fn_td_task_replace_source task_replace_source;
    fn_td_torrent_submit torrent_submit;
    fn_td_media_submit media_submit;
    fn_td_task_query task_query;
    fn_td_engine_poll engine_poll;
    fn_td_engine_capabilities capabilities;
} td_android_bridge;

static td_android_bridge* td_bridge_open(
    const char* checkpoint_dir,
    uint32_t max_active,
    uint32_t max_conns,
    uint64_t buf_budget,
    uint64_t speed_limit,
    int32_t* out_rc
) {
    void* lib = dlopen("libturbodl_engine.so", RTLD_NOW);
    if (!lib) {
        if (out_rc) *out_rc = -1;
        return NULL;
    }
    td_android_bridge* b = (td_android_bridge*)calloc(1, sizeof(td_android_bridge));
    b->lib = lib;
    b->abi_version = (fn_td_abi_version)dlsym(lib, "td_abi_version");
    b->engine_create = (fn_td_engine_create)dlsym(lib, "td_engine_create");
    b->engine_destroy = (fn_td_engine_destroy)dlsym(lib, "td_engine_destroy");
    b->set_speed_limit = (fn_td_engine_set_speed_limit)dlsym(lib, "td_engine_set_speed_limit");
    b->task_submit = (fn_td_task_submit)dlsym(lib, "td_task_submit");
    b->task_control = (fn_td_task_control)dlsym(lib, "td_task_control");
    b->task_forget = (fn_td_task_forget)dlsym(lib, "td_task_forget");
    b->task_replace_source = (fn_td_task_replace_source)dlsym(lib, "td_task_replace_source");
    b->torrent_submit = (fn_td_torrent_submit)dlsym(lib, "td_torrent_submit");
    b->media_submit = (fn_td_media_submit)dlsym(lib, "td_media_submit");
    b->task_query = (fn_td_task_query)dlsym(lib, "td_task_query");
    b->engine_poll = (fn_td_engine_poll)dlsym(lib, "td_engine_poll");
    b->capabilities = (fn_td_engine_capabilities)dlsym(lib, "td_engine_capabilities");
    if (!b->abi_version || b->abi_version() != TD_ABI_VERSION || !b->engine_create || !b->task_submit || !b->task_control || !b->task_query || !b->engine_poll) {
        dlclose(lib);
        free(b);
        if (out_rc) *out_rc = -2;
        return NULL;
    }
    td_engine_options opts;
    memset(&opts, 0, sizeof(opts));
    opts.struct_size = sizeof(td_engine_options);
    opts.abi_version = TD_ABI_VERSION;
    opts.checkpoint_directory = (checkpoint_dir && checkpoint_dir[0]) ? checkpoint_dir : NULL;
    opts.max_active_tasks = max_active ? max_active : 4;
    opts.max_total_connections = max_conns ? max_conns : 512;
    opts.buffer_budget_bytes = buf_budget ? buf_budget : (64ULL << 20);
    opts.global_speed_limit_bytes_per_second = speed_limit;
    int32_t rc = b->engine_create(&opts, &b->eng);
    if (out_rc) *out_rc = rc;
    if (rc != 0 || !b->eng) {
        dlclose(lib);
        free(b);
        return NULL;
    }
    return b;
}

static const char* td_bridge_caps(td_android_bridge* b) {
    if (!b || !b->capabilities) return "{}";
    const char* s = b->capabilities();
    return s ? s : "{}";
}

static int32_t td_bridge_submit(
    td_android_bridge* b,
    const char* url,
    const char* dest,
    const char* stable_key,
    const char* expected_sha256,
    const td_header* headers,
    uint32_t header_count,
    uint32_t connections,
    uint64_t request_window_bytes,
    const td_network_options* network,
    const char* cooldown_group,
    uint32_t retry_count,
    uint32_t connect_ms,
    uint32_t read_ms,
    td_task_id* out_id
) {
    td_transfer_policy pol;
    memset(&pol, 0, sizeof(pol));
    pol.struct_size = sizeof(td_transfer_policy);
    pol.abi_version = TD_ABI_VERSION;
    pol.retry_count = retry_count ? retry_count : 3;
    pol.max_connections_per_host = connections ? connections : 16;
    pol.cooldown_group = (cooldown_group && cooldown_group[0]) ? cooldown_group : NULL;

    td_task_options topts;
    memset(&topts, 0, sizeof(topts));
    topts.struct_size = sizeof(td_task_options);
    topts.abi_version = TD_ABI_VERSION;
    topts.url = url;
    topts.destination = dest;
    topts.stable_key = stable_key;
    topts.expected_sha256 = (expected_sha256 && expected_sha256[0]) ? expected_sha256 : NULL;
    topts.headers = headers;
    topts.header_count = header_count;
    topts.connections = connections ? connections : 16;
    topts.request_window_bytes = request_window_bytes;
    topts.connect_timeout_ms = connect_ms;
    topts.read_timeout_ms = read_ms;
    topts.network = network;
    topts.policy = (cooldown_group && cooldown_group[0]) || retry_count > 0 ? &pol : NULL;
    return b->task_submit(b->eng, &topts, out_id);
}

static int32_t td_bridge_media_submit(
    td_android_bridge* b,
    const char* url,
    const char* dest,
    const char* stable_key,
    const char* expected_sha256,
    const td_header* headers,
    uint32_t header_count,
    uint32_t connections,
    uint64_t request_window_bytes,
    const td_network_options* network,
    const char* cooldown_group,
    uint32_t retry_count,
    uint32_t connect_ms,
    uint32_t read_ms,
    uint32_t protocol,
    uint32_t parallel_segments,
    td_task_id* out_id
) {
    if (!b->media_submit) return 5;
    td_transfer_policy pol;
    memset(&pol, 0, sizeof(pol));
    pol.struct_size = sizeof(td_transfer_policy);
    pol.abi_version = TD_ABI_VERSION;
    pol.retry_count = retry_count ? retry_count : 3;
    pol.max_connections_per_host = connections ? connections : 8;
    pol.cooldown_group = (cooldown_group && cooldown_group[0]) ? cooldown_group : NULL;

    td_task_options topts;
    memset(&topts, 0, sizeof(topts));
    topts.struct_size = sizeof(td_task_options);
    topts.abi_version = TD_ABI_VERSION;
    topts.url = url;
    topts.destination = dest;
    topts.stable_key = stable_key;
    topts.expected_sha256 = (expected_sha256 && expected_sha256[0]) ? expected_sha256 : NULL;
    topts.headers = headers;
    topts.header_count = header_count;
    topts.connections = connections ? connections : 8;
    topts.request_window_bytes = request_window_bytes;
    topts.connect_timeout_ms = connect_ms;
    topts.read_timeout_ms = read_ms;
    topts.network = network;
    topts.policy = (cooldown_group && cooldown_group[0]) || retry_count > 0 ? &pol : NULL;

    td_media_options mopts;
    memset(&mopts, 0, sizeof(mopts));
    mopts.struct_size = sizeof(td_media_options);
    mopts.abi_version = TD_ABI_VERSION;
    mopts.transfer = &topts;
    mopts.protocol = protocol;
    mopts.parallel_segments = parallel_segments ? parallel_segments : 4;
    return b->media_submit(b->eng, &mopts, out_id);
}

static int32_t td_bridge_torrent_submit(
    td_android_bridge* b,
    const char* uri,
    const char* dest_dir,
    const char* stable_key,
    uint32_t peer_limit,
    td_task_id* out_id
) {
    if (!b->torrent_submit) return 5;
    td_torrent_options topts;
    memset(&topts, 0, sizeof(topts));
    topts.struct_size = sizeof(td_torrent_options);
    topts.abi_version = TD_ABI_VERSION;
    topts.torrent_file_or_magnet = uri;
    topts.destination_directory = dest_dir;
    topts.stable_key = stable_key;
    topts.peer_limit = peer_limit;
    return b->torrent_submit(b->eng, &topts, out_id);
}

static int32_t td_bridge_replace_source(
    td_android_bridge* b,
    td_task_id task_id,
    const char* url,
    const td_header* headers,
    uint32_t header_count
) {
    if (!b->task_replace_source) return 5;
    td_source_options sopts;
    memset(&sopts, 0, sizeof(sopts));
    sopts.struct_size = sizeof(td_source_options);
    sopts.abi_version = TD_ABI_VERSION;
    sopts.url = url;
    sopts.headers = headers;
    sopts.header_count = header_count;
    return b->task_replace_source(b->eng, task_id, &sopts);
}

static int32_t td_bridge_control(td_android_bridge* b, td_task_id id, uint32_t cmd) {
    return b->task_control(b->eng, id, cmd);
}

static int32_t td_bridge_forget(td_android_bridge* b, td_task_id id) {
    if (!b || !b->eng || !b->task_forget || id == 0) return 0;
    return b->task_forget(b->eng, id);
}

static int32_t td_bridge_query(td_android_bridge* b, td_task_id id, td_snapshot* out) {
    memset(out, 0, sizeof(td_snapshot));
    out->struct_size = sizeof(td_snapshot);
    out->abi_version = TD_ABI_VERSION;
    return b->task_query(b->eng, id, out);
}

static int32_t td_bridge_poll(td_android_bridge* b, td_event* evs, uint32_t cap, uint32_t* count) {
    return b->engine_poll(b->eng, evs, cap, count);
}

static int32_t td_bridge_set_limit(td_android_bridge* b, uint64_t bps) {
    if (!b->set_speed_limit) return 0;
    return b->set_speed_limit(b->eng, bps);
}

static void td_bridge_close(td_android_bridge* b) {
    if (!b) return;
    if (b->eng && b->engine_destroy) {
        b->engine_destroy(b->eng);
        b->eng = NULL;
    }
    if (b->lib) {
        dlclose(b->lib);
        b->lib = NULL;
    }
    free(b);
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"unsafe"
)

type androidNativeEngine struct {
	mu     sync.Mutex
	bridge *C.td_android_bridge
}

// Open 在 Android 端优先通过 NDK dlopen 直接绑定随包 libturbodl_engine.so 的完整 C-ABI（零 JVM），
// 若运行环境缺失 .so 则回退到内置纯 Go 引擎。
func Open(opts EngineOptions) (Engine, error) {
	if opts.CheckpointDir != "" {
		_ = os.MkdirAll(opts.CheckpointDir, 0o755)
	}
	cCP := C.CString(opts.CheckpointDir)
	defer C.free(unsafe.Pointer(cCP))
	var rc C.int32_t
	b := C.td_bridge_open(
		cCP,
		C.uint32_t(opts.MaxActiveTasks),
		C.uint32_t(opts.MaxTotalConnections),
		C.uint64_t(opts.BufferBudgetBytes),
		C.uint64_t(opts.GlobalSpeedLimitBytes),
		&rc,
	)
	if b != nil {
		return &androidNativeEngine{bridge: b}, nil
	}
	return newFallbackEngine(opts, fmt.Sprintf("Android 纯 Go 多连接引擎（libturbodl_engine.so rc=%d）", int32(rc))), nil
}

func (e *androidNativeEngine) BackendName() string {
	return "Android TurboDL C++20 原生内核 (libturbodl_engine.so · 零 JVM)"
}

func (e *androidNativeEngine) NativeLoaded() bool { return true }

func (e *androidNativeEngine) Capabilities() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return "{}"
	}
	return C.GoString(C.td_bridge_caps(e.bridge))
}

func buildCHeaders(hdrs map[string]string) (*C.td_header, C.uint32_t, func()) {
	if len(hdrs) == 0 {
		return nil, 0, func() {}
	}
	filtered := make([][2]string, 0, min(len(hdrs), 64))
	for k, v := range hdrs {
		if len(filtered) >= 64 {
			break
		}
		ck, cv, ok := sanitizeHeaderEntry(k, v)
		if !ok {
			continue
		}
		filtered = append(filtered, [2]string{ck, cv})
	}
	if len(filtered) == 0 {
		return nil, 0, func() {}
	}
	n := len(filtered)
	arr := (*C.td_header)(C.calloc(C.size_t(n), C.size_t(unsafe.Sizeof(C.td_header{}))))
	slice := unsafe.Slice(arr, n)
	cstrs := make([]unsafe.Pointer, 0, n*2)
	for i, kv := range filtered {
		ck := C.CString(kv[0])
		cv := C.CString(kv[1])
		cstrs = append(cstrs, unsafe.Pointer(ck), unsafe.Pointer(cv))
		slice[i] = C.td_header{name: ck, value: cv}
	}
	cleanup := func() {
		for _, p := range cstrs {
			C.free(p)
		}
		C.free(unsafe.Pointer(arr))
	}
	return arr, C.uint32_t(n), cleanup
}

func buildCNetworkOptions(opts TaskOptions) (*C.td_network_options, func()) {
	if opts.ProxyURL == "" && opts.DoHURL == "" && opts.HTTPVersion == 0 &&
		opts.SFTPUsername == "" && opts.SFTPPassword == "" &&
		opts.SFTPKnownHosts == "" && opts.SFTPPublicKey == "" && opts.SFTPPrivateKey == "" {
		return nil, func() {}
	}
	netOpts := (*C.td_network_options)(C.calloc(1, C.size_t(unsafe.Sizeof(C.td_network_options{}))))
	netOpts.struct_size = C.uint32_t(unsafe.Sizeof(C.td_network_options{}))
	netOpts.abi_version = C.TD_ABI_VERSION
	var cstrs []unsafe.Pointer
	optCStr := func(s string) *C.char {
		t := strings.TrimSpace(s)
		if t == "" {
			return nil
		}
		p := C.CString(t)
		cstrs = append(cstrs, unsafe.Pointer(p))
		return p
	}
	netOpts.username = optCStr(opts.SFTPUsername)
	netOpts.password = optCStr(opts.SFTPPassword)
	netOpts.proxy = optCStr(opts.ProxyURL)
	netOpts.ssh_known_hosts = optCStr(opts.SFTPKnownHosts)
	netOpts.ssh_public_key = optCStr(opts.SFTPPublicKey)
	netOpts.ssh_private_key = optCStr(opts.SFTPPrivateKey)
	netOpts.doh_url = optCStr(opts.DoHURL)
	httpVer := opts.HTTPVersion
	if httpVer > 3 {
		httpVer = 0
	}
	netOpts.http_version = C.uint32_t(httpVer)
	cleanup := func() {
		for _, p := range cstrs {
			C.free(p)
		}
		C.free(unsafe.Pointer(netOpts))
	}
	return netOpts, cleanup
}

type androidCTaskArgs struct {
	cURL     *C.char
	cDst     *C.char
	cKey     *C.char
	cSHA     *C.char
	cCG      *C.char
	hPtr     *C.td_header
	hCnt     C.uint32_t
	netPtr   *C.td_network_options
	conns    C.uint32_t
	winBytes C.uint64_t
	retry    C.uint32_t
	connMs   C.uint32_t
	readMs   C.uint32_t
	cleanup  func()
}

func prepareAndroidCTaskArgs(opts TaskOptions, defaultConns uint32) androidCTaskArgs {
	cleanURL := sanitizeCleanURL(opts.URL)
	cleanDst := strings.TrimSpace(opts.Destination)
	cleanKey := strings.TrimSpace(opts.StableKey)
	if cleanKey == "" {
		cleanKey = "ygm-default"
	}
	cURL := C.CString(cleanURL)
	cDst := C.CString(cleanDst)
	cKey := C.CString(cleanKey)
	var cSHA *C.char
	if sha := sanitizeExpectedSHA256(opts.ExpectedSHA256); sha != "" {
		cSHA = C.CString(sha)
	}
	cCG := C.CString(strings.TrimSpace(opts.CooldownGroup))
	hPtr, hCnt, freeHdrs := buildCHeaders(opts.Headers)
	netPtr, freeNet := buildCNetworkOptions(opts)
	retry := opts.RetryCount
	if retry > 50 {
		retry = 50
	}
	return androidCTaskArgs{
		cURL:     cURL,
		cDst:     cDst,
		cKey:     cKey,
		cSHA:     cSHA,
		cCG:      cCG,
		hPtr:     hPtr,
		hCnt:     hCnt,
		netPtr:   netPtr,
		conns:    C.uint32_t(normalizeConnections(opts.Connections, defaultConns)),
		winBytes: C.uint64_t(normalizeWindowBytes(opts.RequestWindowBytes)),
		retry:    C.uint32_t(retry),
		connMs:   C.uint32_t(normalizeTimeoutMs(opts.ConnectTimeout)),
		readMs:   C.uint32_t(normalizeTimeoutMs(opts.ReadTimeout)),
		cleanup: func() {
			freeNet()
			freeHdrs()
			C.free(unsafe.Pointer(cCG))
			if cSHA != nil {
				C.free(unsafe.Pointer(cSHA))
			}
			C.free(unsafe.Pointer(cKey))
			C.free(unsafe.Pointer(cDst))
			C.free(unsafe.Pointer(cURL))
		},
	}
}

func (e *androidNativeEngine) Submit(_ context.Context, opts TaskOptions) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return 0, errors.New("engine closed")
	}
	args := prepareAndroidCTaskArgs(opts, 16)
	defer args.cleanup()

	var tid C.td_task_id
	rc := C.td_bridge_submit(
		e.bridge, args.cURL, args.cDst, args.cKey, args.cSHA,
		args.hPtr, args.hCnt, args.conns, args.winBytes, args.netPtr,
		args.cCG, args.retry, args.connMs, args.readMs, &tid,
	)
	if int32(rc) != ResultOK {
		return 0, fmt.Errorf("android td_task_submit failed: rc=%d", int32(rc))
	}
	return uint64(tid), nil
}

func (e *androidNativeEngine) SubmitMedia(_ context.Context, opts TaskOptions, protocol uint32, parallelSegments uint32) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return 0, errors.New("engine closed")
	}
	args := prepareAndroidCTaskArgs(opts, 8)
	defer args.cleanup()
	if parallelSegments == 0 {
		parallelSegments = 4
	}
	if parallelSegments > 16 {
		parallelSegments = 16
	}
	if protocol > MediaDASH {
		protocol = MediaAuto
	}

	var tid C.td_task_id
	rc := C.td_bridge_media_submit(
		e.bridge, args.cURL, args.cDst, args.cKey, args.cSHA,
		args.hPtr, args.hCnt, args.conns, args.winBytes, args.netPtr,
		args.cCG, args.retry, args.connMs, args.readMs,
		C.uint32_t(protocol), C.uint32_t(parallelSegments), &tid,
	)
	if int32(rc) != ResultOK {
		return 0, fmt.Errorf("android td_media_submit failed: rc=%d", int32(rc))
	}
	return uint64(tid), nil
}

func (e *androidNativeEngine) SubmitTorrent(_ context.Context, torrentOrMagnet, destDir, stableKey string, peerLimit uint32) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return 0, errors.New("engine closed")
	}
	cURI := C.CString(torrentOrMagnet)
	cDir := C.CString(destDir)
	cKey := C.CString(stableKey)
	defer C.free(unsafe.Pointer(cURI))
	defer C.free(unsafe.Pointer(cDir))
	defer C.free(unsafe.Pointer(cKey))
	var tid C.td_task_id
	rc := C.td_bridge_torrent_submit(e.bridge, cURI, cDir, cKey, C.uint32_t(peerLimit), &tid)
	if int32(rc) != ResultOK {
		return 0, fmt.Errorf("android td_torrent_submit failed: rc=%d", int32(rc))
	}
	return uint64(tid), nil
}

func (e *androidNativeEngine) ReplaceSource(taskID uint64, newURL string, headers map[string]string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return errors.New("engine closed")
	}
	cleanURL := sanitizeCleanURL(newURL)
	if cleanURL == "" {
		return errors.New("replace source: empty url")
	}
	cURL := C.CString(cleanURL)
	defer C.free(unsafe.Pointer(cURL))
	hPtr, hCnt, freeHdrs := buildCHeaders(headers)
	defer freeHdrs()
	rc := C.td_bridge_replace_source(e.bridge, C.td_task_id(taskID), cURL, hPtr, hCnt)
	if int32(rc) != ResultOK {
		return fmt.Errorf("android td_task_replace_source failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *androidNativeEngine) Control(taskID uint64, command uint32) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return errors.New("engine closed")
	}
	rc := C.td_bridge_control(e.bridge, C.td_task_id(taskID), C.uint32_t(command))
	if int32(rc) != ResultOK {
		return fmt.Errorf("android td_task_control failed: rc=%d", int32(rc))
	}
	return nil
}

func convertCSnap(s C.td_snapshot) Snapshot {
	return Snapshot{
		TaskID:             uint64(s.task_id),
		Generation:         uint64(s.generation),
		State:              uint32(s.state),
		Error:              uint32(s.error),
		DownloadedBytes:    uint64(s.downloaded_bytes),
		DurableBytes:       uint64(s.durable_bytes),
		WireBytes:          uint64(s.wire_bytes),
		TotalBytes:         int64(s.total_bytes),
		RequestCount:       uint64(s.request_count),
		ActiveRequests:     uint32(s.active_requests),
		PeakActiveRequests: uint32(s.peak_active_requests),
		HTTPStatus:         uint32(s.http_status),
		SHA256:             C.GoString(&s.sha256[0]),
		Message:            C.GoString(&s.message[0]),
	}
}

func (e *androidNativeEngine) Query(taskID uint64) (Snapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return Snapshot{}, errors.New("engine closed")
	}
	var snap C.td_snapshot
	rc := C.td_bridge_query(e.bridge, C.td_task_id(taskID), &snap)
	if int32(rc) != ResultOK {
		return Snapshot{}, fmt.Errorf("android td_task_query failed: rc=%d", int32(rc))
	}
	return convertCSnap(snap), nil
}

func (e *androidNativeEngine) Poll(maxEvents int) ([]Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return nil, errors.New("engine closed")
	}
	if maxEvents <= 0 {
		maxEvents = 32
	}
	buf := make([]C.td_event, maxEvents)
	var count C.uint32_t
	rc := C.td_bridge_poll(e.bridge, &buf[0], C.uint32_t(maxEvents), &count)
	if int32(rc) != ResultOK {
		return nil, fmt.Errorf("android td_engine_poll failed: rc=%d", int32(rc))
	}
	n := int(count)
	if n > maxEvents {
		n = maxEvents
	}
	out := make([]Event, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, Event{
			Sequence: uint64(buf[i].sequence),
			Kind:     uint32(buf[i].kind),
			Snapshot: convertCSnap(buf[i].snapshot),
		})
	}
	return out, nil
}

func (e *androidNativeEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil || taskID == 0 {
		return nil
	}
	rc := C.td_bridge_forget(e.bridge, C.td_task_id(taskID))
	if int32(rc) != ResultOK && int32(rc) != ResultNotFound {
		return fmt.Errorf("android td_task_forget failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *androidNativeEngine) SetSpeedLimit(bytesPerSec uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge == nil {
		return errors.New("engine closed")
	}
	rc := C.td_bridge_set_limit(e.bridge, C.uint64_t(bytesPerSec))
	if int32(rc) != ResultOK {
		return fmt.Errorf("android td_engine_set_speed_limit failed: rc=%d", int32(rc))
	}
	return nil
}

func (e *androidNativeEngine) SetTaskSpeedLimit(uint64, uint64) error       { return nil }
func (e *androidNativeEngine) ApplyTaskPolicy(uint64, TaskPolicyUpdate) error { return nil }
func (e *androidNativeEngine) SetMaxActiveTasks(uint32) error               { return nil }
func (e *androidNativeEngine) NotifyNetworkChanged() error                  { return nil }
func (e *androidNativeEngine) QueryTransferStats(uint64) (TransferStats, error) {
	return TransferStats{}, nil
}
func (e *androidNativeEngine) QueryHTTPMetrics(uint64) (HTTPMetrics, error) {
	return HTTPMetrics{}, nil
}

func (e *androidNativeEngine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.bridge != nil {
		C.td_bridge_close(e.bridge)
		e.bridge = nil
	}
	return nil
}
