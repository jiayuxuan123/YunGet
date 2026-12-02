package export

import (
	"fmt"
	"sort"
	"strings"
)

// ToCurlCommand 1:1 复刻 core/DirectLinkExport.toCurlCommand。
func ToCurlCommand(rawURL, fileName string, headers map[string]string) string {
	var b strings.Builder
	b.WriteString("curl -L")
	if strings.TrimSpace(fileName) != "" {
		b.WriteString(" -o ")
		b.WriteString(quoteArg(sanitizeFileName(fileName)))
	}
	for _, kv := range filteredHeaders(headers) {
		b.WriteString(" -H ")
		b.WriteString(quoteArg(kv[0] + ": " + kv[1]))
	}
	b.WriteByte(' ')
	b.WriteString(quoteArg(strings.TrimSpace(rawURL)))
	return b.String()
}

// ToAria2Command 1:1 复刻 core/DirectLinkExport.toAria2Command。
func ToAria2Command(rawURL, fileName string, headers map[string]string, connections int) string {
	if connections < 1 {
		connections = 1
	}
	if connections > 16 {
		connections = 16
	}
	var b strings.Builder
	fmt.Fprintf(&b, "aria2c -x %d -s %d", connections, connections)
	if strings.TrimSpace(fileName) != "" {
		b.WriteString(" -o ")
		b.WriteString(quoteArg(sanitizeFileName(fileName)))
	}
	for _, kv := range filteredHeaders(headers) {
		b.WriteString(" --header=")
		b.WriteString(quoteArg(kv[0] + ": " + kv[1]))
	}
	b.WriteByte(' ')
	b.WriteString(quoteArg(strings.TrimSpace(rawURL)))
	return b.String()
}

// HasImportantHeaders 判断直链是否带有防盗链必需请求头。
func HasImportantHeaders(headers map[string]string) bool {
	return len(filteredHeaders(headers)) > 0
}

func filteredHeaders(headers map[string]string) [][2]string {
	var list [][2]string
	for k, v := range headers {
		kt := strings.TrimSpace(k)
		vt := strings.TrimSpace(v)
		if kt == "" || vt == "" || hasControlChars(kt) || hasControlChars(vt) {
			continue
		}
		list = append(list, [2]string{kt, vt})
	}
	sort.Slice(list, func(i, j int) bool {
		return strings.ToLower(list[i][0]) < strings.ToLower(list[j][0])
	})
	return list
}

func sanitizeFileName(raw string) string {
	cleaned := stripControlChars(raw)
	repl := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	out := strings.TrimSpace(repl.Replace(cleaned))
	if out == "" {
		return "download.bin"
	}
	return out
}

func hasControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func stripControlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

func quoteArg(raw string) string {
	clean := stripControlChars(raw)
	return "'" + strings.ReplaceAll(clean, "'", `'\''`) + "'"
}
