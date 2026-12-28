package provider

import "context"

// ProviderSource identifies whether a provider implementation is built into the host
// or dynamically loaded from an external plugin.
type ProviderSource string

const (
	ProviderSourceBuiltin ProviderSource = "builtin"
	ProviderSourcePlugin  ProviderSource = "plugin"
)

// ProviderMeta describes a unified CloudProvider for both built-ins and plugins.
type ProviderMeta struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Version       string         `json:"version,omitempty"`
	Source        ProviderSource `json:"source"`
	Priority      int            `json:"priority"`
	MatchPatterns []string       `json:"matchPatterns,omitempty"`
	Capabilities  []string       `json:"capabilities,omitempty"`
}

// LoginFieldSpec describes one input field required for a provider login flow.
type LoginFieldSpec struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// LoginSpec describes how a provider authenticates user accounts.
type LoginSpec struct {
	ProviderID   string           `json:"providerId"`
	Method       string           `json:"method"`
	Fields       []LoginFieldSpec `json:"fields,omitempty"`
	HelpURL      string           `json:"helpUrl,omitempty"`
	Instructions string           `json:"instructions,omitempty"`
}

// AccountSummary holds non-sensitive account metadata safe for UI display and export.
// Secrets, cookies, and tokens must never be placed in AccountSummary.
type AccountSummary struct {
	AccountID     string            `json:"accountId"`
	ProviderID    string            `json:"providerId"`
	DisplayName   string            `json:"displayName"`
	IsDefault     bool              `json:"isDefault,omitempty"`
	Status        string            `json:"status,omitempty"`
	QuotaUsed     int64             `json:"quotaUsed,omitempty"`
	QuotaTotal    int64             `json:"quotaTotal,omitempty"`
	UpdatedAtUnix int64             `json:"updatedAtUnix,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
}

// DirEntry represents a single file or folder returned by a provider listing.
type DirEntry struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Path           string            `json:"path,omitempty"`
	IsDir          bool              `json:"isDir"`
	Size           int64             `json:"size,omitempty"`
	MimeType       string            `json:"mimeType,omitempty"`
	ModifiedAtUnix int64             `json:"modifiedAtUnix,omitempty"`
	ParentID       string            `json:"parentId,omitempty"`
	ETag           string            `json:"etag,omitempty"`
	Extra          map[string]string `json:"extra,omitempty"`
}

// DirPage holds a paginated directory listing response.
type DirPage struct {
	Entries    []DirEntry `json:"entries"`
	NextCursor string     `json:"nextCursor,omitempty"`
	HasMore    bool       `json:"hasMore,omitempty"`
	Total      int64      `json:"total,omitempty"`
}

// ShareResolution describes entries extracted from a public or password-protected share URL.
type ShareResolution struct {
	ProviderID    string            `json:"providerId"`
	ShareURL      string            `json:"shareUrl"`
	Title         string            `json:"title,omitempty"`
	Entries       []DirEntry        `json:"entries"`
	HasPassword   bool              `json:"hasPassword,omitempty"`
	ExpiresAtUnix int64             `json:"expiresAtUnix,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
}

// EngineStrategyHint advises the download engine on connection and chunking strategy.
type EngineStrategyHint struct {
	MaxConnections      int               `json:"maxConnections,omitempty"`
	ChunkSizeBytes      int64             `json:"chunkSizeBytes,omitempty"`
	MinPartBytes        int64             `json:"minPartBytes,omitempty"`
	RequireSingleStream bool              `json:"requireSingleStream,omitempty"`
	PreferHTTP1         bool              `json:"preferHttp1,omitempty"`
	RetryLimit          int               `json:"retryLimit,omitempty"`
	UserAgent           string            `json:"userAgent,omitempty"`
	Extra               map[string]string `json:"extra,omitempty"`
}

// DirectLinkResult contains a resolved downloadable direct URL plus request headers and engine hints.
type DirectLinkResult struct {
	URL           string             `json:"url"`
	FileName      string             `json:"fileName,omitempty"`
	Size          int64              `json:"size,omitempty"`
	Headers       map[string]string  `json:"headers,omitempty"`
	ExpiresAtUnix int64              `json:"expiresAtUnix,omitempty"`
	Hint          EngineStrategyHint `json:"hint,omitempty"`
	Extra         map[string]string  `json:"extra,omitempty"`
}

// CloudProvider is the unified cross-platform interface implemented by both
// built-in cloud drives and dynamically loaded external plugins.
type CloudProvider interface {
	Meta() ProviderMeta
	MatchURL(rawURL string) bool
	LoginSpec() LoginSpec
	ListDir(ctx context.Context, accountID, dirID, cursor string) (DirPage, error)
	ResolveShare(ctx context.Context, shareURL, password string) (ShareResolution, error)
	ResolveDirectLink(ctx context.Context, accountID string, entry DirEntry) (DirectLinkResult, error)
}
