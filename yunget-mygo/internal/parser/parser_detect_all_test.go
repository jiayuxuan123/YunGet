package parser

import "testing"

func TestDetectNewC139URLVariants(t *testing.T) {
	cases := []struct {
		input string
		want  string
		pwd   string
	}{
		{"https://caiyun.139.com/w/i/2i5AbCdEf123 提取码: abcd", "2i5AbCdEf123", "abcd"},
		{"https://yun.139.com/w/i/2i5XyZ789?pwd=9876", "2i5XyZ789", "9876"},
		{"https://caiyun.139.com/m/i?1A2B3C4D5E 提取码：qwer", "1A2B3C4D5E", "qwer"},
		{"https://yun.139.com/sharewap/#/m/i?9Z8Y7X6W 密码:1234", "9Z8Y7X6W", "1234"},
	}
	for _, tc := range cases {
		got := Detect(tc.input)
		if got == nil || got.Platform != "c139" {
			t.Fatalf("Detect(%q) = %+v, want c139", tc.input, got)
		}
		if got.ShareID != tc.want || got.Password != tc.pwd {
			t.Fatalf("Detect(%q) = (sid=%q, pwd=%q), want (%q, %q)", tc.input, got.ShareID, got.Password, tc.want, tc.pwd)
		}
	}
}

func TestDetectAllMixedBatchDeduplicatesAndPairsLocalPasswords(t *testing.T) {
	msg := `
群友合集：
夸克 https://pan.quark.cn/s/abc123456 提取码：q1w2  百度 https://pan.baidu.com/s/1xyz987654
提取码: b3c4
重复夸克 https://pan.quark.cn/s/abc123456
移动 caiyun.139.com/w/i/2i5DemoKey 密码：m5n6
直链 https://example.com/tool.zip
`
	got := DetectAll(msg)
	if len(got) != 4 {
		t.Fatalf("DetectAll got %d items (%+v), want 4", len(got), got)
	}
	if got[0].Platform != "quark" || got[0].Password != "q1w2" {
		t.Fatalf("item[0] = %+v, want quark q1w2", got[0])
	}
	if got[1].Platform != "baidu" || got[1].Password != "b3c4" {
		t.Fatalf("item[1] = %+v, want baidu b3c4", got[1])
	}
	if got[2].Platform != "c139" || got[2].ShareID != "2i5DemoKey" || got[2].Password != "m5n6" {
		t.Fatalf("item[2] = %+v, want c139 2i5DemoKey m5n6", got[2])
	}
	if got[3].Platform != "direct" || got[3].Password != "" {
		t.Fatalf("item[3] = %+v, want direct without leaked pwd", got[3])
	}
}
