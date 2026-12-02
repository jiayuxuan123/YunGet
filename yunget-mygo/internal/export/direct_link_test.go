package export

import (
	"strings"
	"testing"
)

func TestQuoteArgAndCommandInjectionPrevention(t *testing.T) {
	// 控制字符（\r\n\x00）剔除 + POSIX 单引号 + $ 与反引号不进双引号
	evilURL := "https://example.com/file?a=$(whoami)&b=`id`\r\n\x00;rm -rf /"
	evilName := "it's $(id)\n\r\x00.bin"
	headers := map[string]string{
		"Referer":    "https://example.com/'ref'/$HOME",
		"X-Inject":   "ok\r\nEvil: 1",
		"X-Null":     "bad\x00val",
		"User-Agent": "YunGet/`uname`",
	}

	curlCmd := ToCurlCommand(evilURL, evilName, headers)
	if strings.ContainsAny(curlCmd, "\r\n\x00") {
		t.Fatalf("curl command contains control chars: %q", curlCmd)
	}
	if strings.Contains(curlCmd, `"`) {
		t.Fatalf("curl command must use POSIX single quotes rather than double quotes: %q", curlCmd)
	}
	if !strings.Contains(curlCmd, `'https://example.com/file?a=$(whoami)&b=`+"`id`"+`;rm -rf /'`) {
		t.Fatalf("expected single-quoted URL without control chars, got %q", curlCmd)
	}
	if !strings.Contains(curlCmd, `'it'\''s $(id).bin'`) {
		t.Fatalf("expected single quote escaping in filename, got %q", curlCmd)
	}
	if !strings.Contains(curlCmd, `'Referer: https://example.com/'\''ref'\''/$HOME'`) {
		t.Fatalf("expected single-quoted Referer header, got %q", curlCmd)
	}
	if strings.Contains(curlCmd, "X-Inject") || strings.Contains(curlCmd, "X-Null") {
		t.Fatalf("expected headers with control chars to be filtered out, got %q", curlCmd)
	}

	ariaCmd := ToAria2Command("https://example.com/$PATH", "out.bin", headers, 99)
	if !strings.HasPrefix(ariaCmd, "aria2c -x 16 -s 16 ") {
		t.Fatalf("expected connections clamped to 16, got %q", ariaCmd)
	}
	if strings.Contains(ariaCmd, `"`) {
		t.Fatalf("aria2 command must not use double quotes: %q", ariaCmd)
	}
	if !HasImportantHeaders(map[string]string{"Referer": "https://a.com"}) {
		t.Fatal("expected HasImportantHeaders true")
	}
	if HasImportantHeaders(map[string]string{"Bad": "a\nb"}) {
		t.Fatal("expected header with newline to be ignored")
	}
}
