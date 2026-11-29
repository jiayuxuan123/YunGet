package cdp

import "testing"

func TestDomainMatchesAndFormatCookieHeader(t *testing.T) {
	if !DomainMatches(".pan.quark.cn", "quark.cn") {
		t.Fatal("expected subdomain match")
	}
	if DomainMatches("evilquark.cn", "quark.cn") {
		t.Fatal("unexpected suffix false positive")
	}
	hdr := FormatCookieHeader([]Cookie{
		{Name: "__pus", Value: "aaa", Domain: ".quark.cn"},
		{Name: "other", Value: "bbb", Domain: ".example.com"},
		{Name: "__puus", Value: "ccc", Domain: "pan.quark.cn"},
	}, []string{"quark.cn"})
	if hdr != "__pus=aaa; __puus=ccc" {
		t.Fatalf("unexpected cookie header: %q", hdr)
	}
}
