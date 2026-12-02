package policy

import "testing"

func TestEffectiveConnectionsDefaultsAndOverrides(t *testing.T) {
	direct := "https://releases.example.com/archive.bin"
	if got := EffectiveConnections("direct", direct, 512, 0, true, nil, 512); got != 512 {
		t.Fatalf("direct expected 512, got %d", got)
	}
	if got := EffectiveConnections("xunlei", direct, 512, 0, true, nil, 512); got != 8 {
		t.Fatalf("xunlei default expected 8, got %d", got)
	}
	if got := EffectiveConnections("baidu", direct, 512, 0, true, nil, 512); got != 4 {
		t.Fatalf("baidu default expected 4, got %d", got)
	}
	if got := EffectiveConnections("quark", direct, 512, 0, true, nil, 512); got != 128 {
		t.Fatalf("quark default expected 128, got %d", got)
	}
	if got := EffectiveConnections("pikpak", direct, 512, 0, true, nil, 512); got != 8 {
		t.Fatalf("pikpak default expected 8, got %d", got)
	}
	if got := EffectiveConnections("aliyun", direct, 512, 0, true, nil, 512); got != 8 {
		t.Fatalf("aliyun default expected 8, got %d", got)
	}
	if got := EffectiveConnections("pan115", "https://cdn.115.com/f?c=2", 512, 0, true, nil, 512); got != 2 {
		t.Fatalf("pan115 c=2 expected 2, got %d", got)
	}
	// Custom override higher than default
	if got := EffectiveConnections("xunlei", direct, 16, 0, true, map[string]int{"xunlei": 64}, 512); got != 64 {
		t.Fatalf("xunlei override expected 64, got %d", got)
	}
	// FollowGlobal
	if got := EffectiveConnections("baidu", direct, 128, 0, true, map[string]int{"baidu": FollowGlobal}, 512); got != 128 {
		t.Fatalf("baidu follow global expected 128, got %d", got)
	}
	// Strict backoff on consecutive 429/503
	if got := EffectiveConnections("xunlei", direct, 64, 2, true, nil, 512); got != 2 {
		t.Fatalf("xunlei backoff(2) expected 2, got %d", got)
	}
}

func TestSourceKeyCloudDriveDomains(t *testing.T) {
	cases := []struct {
		rawURL string
		want   string
	}{
		{"https://pc.woozooo.com/mydisk.php", "lanzou"},
		{"https://wwz.lanzoux.com/iabc123", "lanzou"},
		{"https://pan.lanzouv.com/b001", "lanzou"},
		{"https://lanzou.com/abc", "lanzou"},
		{"https://www.ilanzou.com/s/12345", "ilanzou"},
		{"https://ilanzou.com/s/12345", "ilanzou"},
		{"https://www.guangyapan.com/s/xyz", "guangya"},
		{"https://www.feijipan.com/s/xyz", "feijipan"},
		{"https://share.feijix.com/s/xyz", "feijipan"},
		{"https://evillanzou.com/s/xyz", ""},
		{"https://lanzou.evil.com/s/xyz", ""},
	}
	for _, tc := range cases {
		if got := SourceKey("", tc.rawURL, ""); got != tc.want {
			t.Fatalf("SourceKey(%q) = %q, want %q", tc.rawURL, got, tc.want)
		}
	}
}
