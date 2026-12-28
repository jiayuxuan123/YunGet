package uiapp

import (
	"strings"
	"testing"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

func TestYunIRDecodeAndEventIDs(t *testing.T) {
	raw := `[
		{
			"key": "root",
			"kind": "column",
			"children": [
				{ "key": "hdr", "kind": "heading", "props": { "text": "配置面板" } },
				{ "key": "note", "kind": "text", "props": { "text": "同步状态", "extra": null, "tags": ["a", "b"] } },
				{ "key": "inp", "kind": "field", "props": { "fieldId": "token-input", "label": "令牌", "value": "abc" } },
				{ "key": "sw", "kind": "switch", "props": { "fieldId": "auto-sync", "label": "自动同步", "checked": true } },
				{ "key": "sl", "kind": "slider", "props": { "label": "并发", "min": 1, "max": 16, "numValue": 4 } },
				{ "key": "btn", "kind": "button", "props": { "actionId": "do-save", "label": "保存", "action": "save" } },
				{ "key": "btn-fallback", "kind": "button", "props": { "label": "刷新" } },
				{ "key": "mystery", "kind": "future_widget", "props": { "text": "keep" } }
			]
		},
		{
			"key": "other-branch",
			"kind": "card",
			"props": { "title": "状态" },
			"children": [
				{ "key": "hdr", "kind": "kv", "props": { "label": "节点", "value": "OK" } }
			]
		}
	]`

	nodes, err := DecodeYunIR(raw)
	if err != nil {
		t.Fatalf("DecodeYunIR failed: %v", err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 root nodes, got %d", len(nodes))
	}
	children := nodes[0].Children
	if len(children) != 8 {
		t.Fatalf("expected 8 children, got %d", len(children))
	}

	// Stable fieldId / actionId extraction and key fallback.
	if got := children[2].EventID(); got != "token-input" {
		t.Fatalf("field EventID = %q, want token-input", got)
	}
	if got := children[3].EventID(); got != "auto-sync" {
		t.Fatalf("switch EventID = %q, want auto-sync", got)
	}
	if got := children[4].EventID(); got != "sl" {
		t.Fatalf("slider EventID fallback = %q, want sl", got)
	}
	if got := children[5].EventID(); got != "do-save" {
		t.Fatalf("button EventID = %q, want do-save", got)
	}
	if got := children[6].EventID(); got != "btn-fallback" {
		t.Fatalf("button EventID fallback = %q, want btn-fallback", got)
	}

	// Unknown block is safely preserved.
	if children[7].Type != "future_widget" || children[7].Key != "mystery" {
		t.Fatalf("unknown node corrupted: %+v", children[7])
	}
	if children[1].Props["extra"] != nil {
		t.Fatalf("expected null prop preserved as nil, got %#v", children[1].Props["extra"])
	}
}

func TestYunIRDecodeRejectsDuplicateSiblingKeysAndInvalidJSON(t *testing.T) {
	cases := []struct {
		name string
		json string
		want string
	}{
		{
			name: "top-level duplicate",
			json: `[{"key":"a","kind":"text"},{"key":"a","kind":"text"}]`,
			want: "duplicate sibling key: a",
		},
		{
			name: "nested duplicate",
			json: `[{"key":"p","kind":"col","children":[{"key":"c","kind":"text"},{"key":"c","kind":"rule"}]}]`,
			want: "duplicate sibling key: c",
		},
		{
			name: "non-array root",
			json: `{"key":"a","kind":"text"}`,
			want: "JSON array",
		},
		{
			name: "missing kind",
			json: `[{"key":"a"}]`,
			want: "kind",
		},
		{
			name: "empty key",
			json: `[{"key":"","kind":"text"}]`,
			want: "key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeYunIR(tc.json)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestYunIRRenderSurfaceNativeAndUnknownFallback(t *testing.T) {
	raw := `[
		{ "key": "scr", "kind": "screen", "children": [
			{ "key": "card1", "kind": "card", "props": { "title": "云端面板" }, "children": [
				{ "key": "h1", "kind": "heading", "props": { "text": "连接状态" } },
				{ "key": "t1", "kind": "text", "props": { "text": "已就绪" } },
				{ "key": "kv1", "kind": "kv", "props": { "label": "速率", "value": "12 MB/s" } },
				{ "key": "r1", "kind": "rule" },
				{ "key": "f1", "kind": "field", "props": { "fieldId": "endpoint", "label": "地址" } },
				{ "key": "sw1", "kind": "toggle", "props": { "fieldId": "tls", "label": "启用加密", "checked": false } },
				{ "key": "sl1", "kind": "slider", "props": { "fieldId": "threads", "label": "线程", "min": 1, "max": 8, "numValue": 4 } },
				{ "key": "pr1", "kind": "progress", "props": { "label": "进度", "numValue": 65 } },
				{ "key": "row1", "kind": "row", "children": [
					{ "key": "b1", "kind": "button", "props": { "actionId": "apply-btn", "label": "应用", "action": "apply" } }
				]},
				{ "key": "u1", "kind": "unknown_block_xyz" }
			]}
		]}
	]`

	nodes, err := DecodeYunIR(raw)
	if err != nil {
		t.Fatalf("DecodeYunIR failed: %v", err)
	}

	state := map[string]string{"endpoint": "https://api.example.com"}
	var gotEvent, gotAction string
	var gotPayload any

	tester := ui.NewTester(func(c *ui.Context) {
		RenderYunIRSurface(c, LightPalette, nodes, state, func(eventID, action string, payload any) {
			gotEvent = eventID
			gotAction = action
			gotPayload = payload
		})
	}, 800, 900)

	for _, expected := range []string{"云端面板", "连接状态", "已就绪", "12 MB/s", "应用", "Unsupported block: unknown_block_xyz"} {
		if !tester.HasText(expected) {
			t.Fatalf("expected rendered text %q, got texts: %v", expected, tester.Texts())
		}
	}

	if err := tester.Click("应用"); err != nil {
		t.Fatalf("click button failed: %v", err)
	}
	if gotEvent != "apply-btn" || gotAction != "click" || gotPayload != "apply" {
		t.Fatalf("unexpected button callback: event=%q action=%q payload=%#v", gotEvent, gotAction, gotPayload)
	}
}
