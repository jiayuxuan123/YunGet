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
	if got := EffectiveConnections("quark", direct, 512, 0, true, nil, 512); got != 64 {
		t.Fatalf("quark default expected 64, got %d", got)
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
