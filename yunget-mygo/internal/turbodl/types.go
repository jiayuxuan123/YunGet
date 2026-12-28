package turbodl

import "context"

// ABI 常量与 TurboDL/native/engine/include/turbodl/engine.h 完全对齐。
const (
	ABIVersion uint32 = 1

	ResultOK          int32 = 0
	ResultInvalid     int32 = 1
	ResultNotFound    int32 = 2
	ResultBusy        int32 = 3
	ResultIOError     int32 = 4
	ResultUnsupported int32 = 5
	ResultInternal    int32 = 6

	StateQueued       uint32 = 0
	StateProbing      uint32 = 1
	StateTransferring uint32 = 2
	StatePausing      uint32 = 3
	StatePaused       uint32 = 4
	StateVerifying    uint32 = 5
	StateCompleted    uint32 = 6
	StateFailed       uint32 = 7
	StateCancelled    uint32 = 8

	CmdPause  uint32 = 1
	CmdResume uint32 = 2
	CmdCancel uint32 = 3

	EventState    uint32 = 1
	EventProgress uint32 = 2

	MediaAuto uint32 = 0
	MediaHLS  uint32 = 1
	MediaDASH uint32 = 2

	TransferWholeFile                uint32 = 1
	TransferRestartUnverifiableCache uint32 = 2
	TransferSkipFinalHash            uint32 = 4
	TransferAutoConcurrency          uint32 = 8
	TransferDisableDynamicSplit      uint32 = 16
	TransferDisableTailAssist        uint32 = 32
	TransferSlowStart                uint32 = 64

	NetInsecureTLS uint32 = 1
)

type EngineOptions struct {
	CheckpointDir         string
	MaxActiveTasks        uint32
	MaxTotalConnections   uint32
	BufferBudgetBytes     uint64
	GlobalSpeedLimitBytes uint64
	AllowLoopback         bool // 仅用于本地单元测试，生产环境必须为 false
}

type TaskOptions struct {
	URL                string
	Destination        string
	StableKey          string
	ExpectedSHA256     string
	Headers            map[string]string
	Connections           uint32
	MaxConnectionsPerHost uint32
	RequestWindowBytes    uint64
	CooldownGroup         string
	RetryCount            uint32
	ConnectTimeout        uint32 // 毫秒（若传入 1..999 自动视为秒并乘以 1000）
	ReadTimeout           uint32 // 毫秒（若传入 1..999 自动视为秒并乘以 1000）
	ProxyURL              string
	DoHURL                string
	HTTPVersion           uint32 // 0=自动, 1=HTTP/1.1, 2=HTTP/2, 3=HTTP/3
	InsecureTLS           bool
	SFTPUsername          string
	SFTPPassword       string
	SFTPKnownHosts     string
	SFTPPublicKey      string
	SFTPPrivateKey     string
	TransferFlags      uint32
}

type Snapshot struct {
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
	SHA256             string
	Message            string
}

type Event struct {
	Sequence uint64
	Kind     uint32
	Snapshot Snapshot
}

type TransferStats struct {
	ReusedBytes       uint64
	InvalidatedBytes  uint64
	TailHandoffs      uint64
	RangeBytes        uint64
	ConcurrencyTarget uint32
	Identity          uint32
}

type HTTPMetrics struct {
	FinishedRequests      uint64
	NewConnections        uint64
	TaskFirstByteMicros   uint64
	NegotiatedVersions    uint32 // bit 0 HTTP/1, bit 1 HTTP/2, bit 2 HTTP/3
	ActiveStreams         uint32
	ActiveConnections     uint32
	PeakConnections       uint32
}

func (m HTTPMetrics) ProtocolLabel() string {
	switch {
	case m.NegotiatedVersions&4 != 0:
		return "HTTP/3"
	case m.NegotiatedVersions&2 != 0:
		return "HTTP/2"
	case m.NegotiatedVersions&1 != 0:
		return "HTTP/1.1"
	default:
		return "待协商"
	}
}

// Engine 是 TurboDL 原生 C-ABI 引擎的跨平台纯 Go 接口（零 JVM）。
// TaskPolicyUpdate 对应 C ABI td_task_policy_update，供可插拔策略层在低频控制点热调任务参数。
const (
	PolicyMaskConnections    uint32 = 1 << 0
	PolicyMaskRequestWindow  uint32 = 1 << 1
	PolicyMaskTransferFlags  uint32 = 1 << 2
	PolicyMaskHTTPVersion    uint32 = 1 << 3
	PolicyMaskSpeedLimit     uint32 = 1 << 4
	PolicyMaskRetryDelayMs   uint32 = 1 << 5
)

type TaskPolicyUpdate struct {
	Mask               uint32
	Connections        uint32
	RequestWindowBytes uint64
	TransferFlags      uint32
	HTTPVersion        uint32
	SpeedLimitBytes    uint64
	RetryDelayMs       uint32
}

type Engine interface {
	BackendName() string
	NativeLoaded() bool
	Capabilities() string
	Submit(ctx context.Context, opts TaskOptions) (uint64, error)
	SubmitMedia(ctx context.Context, opts TaskOptions, protocol uint32, parallelSegments uint32) (uint64, error)
	SubmitTorrent(ctx context.Context, torrentOrMagnet, destDir, stableKey string, peerLimit uint32) (uint64, error)
	ReplaceSource(taskID uint64, newURL string, headers map[string]string) error
	Control(taskID uint64, command uint32) error
	Forget(taskID uint64) error
	Query(taskID uint64) (Snapshot, error)
	QueryTransferStats(taskID uint64) (TransferStats, error)
	QueryHTTPMetrics(taskID uint64) (HTTPMetrics, error)
	Poll(maxEvents int) ([]Event, error)
	SetSpeedLimit(bytesPerSec uint64) error
	SetTaskSpeedLimit(taskID uint64, bytesPerSec uint64) error
	ApplyTaskPolicy(taskID uint64, update TaskPolicyUpdate) error
	SetMaxActiveTasks(maxTasks uint32) error
	NotifyNetworkChanged() error
	Close() error
}

func StateLabel(state uint32) string {
	switch state {
	case StateQueued:
		return "等待中"
	case StateProbing:
		return "探测中"
	case StateTransferring:
		return "下载中"
	case StatePausing:
		return "暂停中"
	case StatePaused:
		return "已暂停"
	case StateVerifying:
		return "校验中"
	case StateCompleted:
		return "已完成"
	case StateFailed:
		return "失败"
	case StateCancelled:
		return "已取消"
	default:
		return "未知"
	}
}

func ResultLabel(rc int32) string {
	switch rc {
	case ResultOK:
		return "成功"
	case ResultInvalid:
		return "任务参数无效"
	case ResultNotFound:
		return "任务不存在"
	case ResultBusy:
		return "目标文件正在由另一任务写入或任务繁忙"
	case ResultIOError:
		return "目标目录不可访问、路径受限或文件被占用"
	case ResultUnsupported:
		return "当前协议或链接不受支持"
	case ResultInternal:
		return "引擎内部异常（请检查保存目录权限或磁盘状态）"
	default:
		return "未知引擎错误"
	}
}
