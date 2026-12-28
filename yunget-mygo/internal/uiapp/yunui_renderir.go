package uiapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"weak"

	s "github.com/egoist/mygo/style"
	realui "github.com/egoist/mygo/ui"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

// YunIRNode mirrors Android RenderIR.kt / YunGenUIRenderer.kt node schema 1:1.
type YunIRNode struct {
	Key      string         `json:"key"`
	Type     string         `json:"kind"`
	Props    map[string]any `json:"props,omitempty"`
	Children []YunIRNode    `json:"children,omitempty"`
}

// EventID returns the stable actionId / fieldId for interactive nodes,
// falling back to Key when absent or empty. Matches Android YunIRNode.eventId 1:1.
func (n YunIRNode) EventID() string {
	if n.Props != nil {
		keys := []string{"fieldId", "actionId"}
		if strings.EqualFold(n.Type, "button") {
			keys = []string{"actionId", "fieldId"}
		}
		for _, k := range keys {
			if id, ok := n.Props[k].(string); ok && id != "" {
				return id
			}
		}
	}
	return n.Key
}

// DecodeYunIR parses a RenderIR JSON array snapshot produced by outlineToRenderIR
// or compiledDocToRenderIR, enforcing non-empty key/kind and unique sibling keys.
func DecodeYunIR(jsonText string) ([]YunIRNode, error) {
	dec := json.NewDecoder(strings.NewReader(jsonText))
	var rawArray []json.RawMessage
	if err := dec.Decode(&rawArray); err != nil {
		return nil, fmt.Errorf("yunir: root must be a JSON array: %w", err)
	}
	if rawArray == nil {
		return nil, errors.New("yunir: root must be a JSON array")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("yunir: unexpected trailing JSON data")
	}
	return decodeYunIRNodes(rawArray)
}

func decodeYunIRNodes(rawArray []json.RawMessage) ([]YunIRNode, error) {
	seen := make(map[string]struct{}, len(rawArray))
	nodes := make([]YunIRNode, 0, len(rawArray))
	for i, raw := range rawArray {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			return nil, fmt.Errorf("yunir: node at index %d must be an object", i)
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, fmt.Errorf("yunir: invalid node object at index %d: %w", i, err)
		}
		key, err := decodeRequiredString(obj, "key", i)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[key]; dup {
			return nil, fmt.Errorf("duplicate sibling key: %s", key)
		}
		seen[key] = struct{}{}

		kind, err := decodeRequiredString(obj, "kind", i)
		if err != nil {
			return nil, err
		}

		props := map[string]any{}
		if rawProps, ok := obj["props"]; ok {
			pTrim := bytes.TrimSpace(rawProps)
			if len(pTrim) > 0 && !bytes.Equal(pTrim, []byte("null")) {
				if pTrim[0] != '{' {
					return nil, fmt.Errorf("yunir: node %q props must be an object", key)
				}
				if err := json.Unmarshal(pTrim, &props); err != nil {
					return nil, fmt.Errorf("yunir: invalid props on node %q: %w", key, err)
				}
			}
		}

		var children []YunIRNode
		if rawChildren, ok := obj["children"]; ok {
			cTrim := bytes.TrimSpace(rawChildren)
			if len(cTrim) > 0 && !bytes.Equal(cTrim, []byte("null")) {
				if cTrim[0] != '[' {
					return nil, fmt.Errorf("yunir: node %q children must be an array", key)
				}
				var childObjs []json.RawMessage
				if err := json.Unmarshal(cTrim, &childObjs); err != nil {
					return nil, fmt.Errorf("yunir: invalid children on node %q: %w", key, err)
				}
				children, err = decodeYunIRNodes(childObjs)
				if err != nil {
					return nil, err
				}
			}
		}

		nodes = append(nodes, YunIRNode{
			Key:      key,
			Type:     kind,
			Props:    props,
			Children: children,
		})
	}
	return nodes, nil
}

func decodeRequiredString(obj map[string]json.RawMessage, field string, idx int) (string, error) {
	raw, ok := obj[field]
	if !ok {
		return "", fmt.Errorf("yunir: node at index %d missing required field %q", idx, field)
	}
	var val string
	if err := json.Unmarshal(raw, &val); err != nil {
		return "", fmt.Errorf("yunir: node at index %d field %q must be a string", idx, field)
	}
	if val == "" {
		return "", fmt.Errorf("yunir: node at index %d field %q must not be empty", idx, field)
	}
	return val, nil
}

// Per-context signal store keeps native TextInput/Slider state stable across rebuilds
// and releases automatically when the underlying *realui.Context is garbage collected.
type yunIRCtxStore struct {
	mu      sync.Mutex
	strings map[string]*realui.Signal[string]
	floats  map[string]*realui.Signal[float64]
}

var yunIRCtxStores sync.Map // map[weak.Pointer[realui.Context]]*yunIRCtxStore

func getYunIRCtxStore(raw *realui.Context) *yunIRCtxStore {
	if raw == nil {
		return &yunIRCtxStore{
			strings: make(map[string]*realui.Signal[string]),
			floats:  make(map[string]*realui.Signal[float64]),
		}
	}
	wp := weak.Make(raw)
	if v, ok := yunIRCtxStores.Load(wp); ok {
		return v.(*yunIRCtxStore)
	}
	st := &yunIRCtxStore{
		strings: make(map[string]*realui.Signal[string]),
		floats:  make(map[string]*realui.Signal[float64]),
	}
	actual, loaded := yunIRCtxStores.LoadOrStore(wp, st)
	if !loaded {
		runtime.AddCleanup(raw, func(k weak.Pointer[realui.Context]) {
			yunIRCtxStores.Delete(k)
		}, wp)
	}
	return actual.(*yunIRCtxStore)
}

func (st *yunIRCtxStore) stringSignal(key, initial string) *realui.Signal[string] {
	st.mu.Lock()
	defer st.mu.Unlock()
	if sig, ok := st.strings[key]; ok {
		if sig.Peek() != initial {
			sig.Set(initial)
		}
		return sig
	}
	sig := realui.NewSignal(initial)
	st.strings[key] = sig
	return sig
}

func (st *yunIRCtxStore) floatSignal(key string, initial float64) *realui.Signal[float64] {
	st.mu.Lock()
	defer st.mu.Unlock()
	if sig, ok := st.floats[key]; ok {
		if sig.Peek() != initial {
			sig.Set(initial)
		}
		return sig
	}
	sig := realui.NewSignal(initial)
	st.floats[key] = sig
	return sig
}

// RenderYunIRSurface natively renders YunUI RenderIR nodes with MyGo UI primitives
// and the active Palette (zero WebView). Unknown blocks fall back to a compact bordered card.
func RenderYunIRSurface(c *ui.Context, p Palette, nodes []YunIRNode, state map[string]string, onAction func(eventID, action string, payload any)) {
	if c == nil || len(nodes) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(p.ScaledSpace(12)).Children(func() {
		for _, node := range nodes {
			renderYunIRNode(c, p, node, node.Key, state, onAction)
		}
	})
}

func renderYunIRNode(c *ui.Context, p Palette, node YunIRNode, pathKey string, state map[string]string, onAction func(string, string, any)) {
	label := yunIRLabel(node.Props)
	eventID := node.EventID()
	emit := func(action string, payload any) {
		if onAction != nil {
			onAction(eventID, action, payload)
		}
	}

	switch strings.ToLower(node.Type) {
	case "col", "column", "screen", "phone", "route":
		ui.Column(c.Key("ir-col-" + pathKey)).FillWidth().Gap(p.ScaledSpace(10)).Children(func() {
			for _, child := range node.Children {
				renderYunIRNode(c, p, child, pathKey+"/"+child.Key, state, onAction)
			}
		})

	case "row", "grid":
		ui.Row(c.Key("ir-row-" + pathKey)).FillWidth().Wrap().Gap(p.ScaledSpace(8)).AlignItems(ui.Center).Children(func() {
			for _, child := range node.Children {
				renderYunIRNode(c, p, child, pathKey+"/"+child.Key, state, onAction)
			}
		})

	case "card", "box", "callout":
		CardSurface(c.Key("ir-card-"+pathKey), p, 14, func() {
			title := yunIRPropString(node.Props, "title")
			if title == "" {
				title = yunIRPropString(node.Props, "label")
			}
			if title != "" {
				ui.Text(c, title).FontSize(p.ScaledFont(15)).Bold().TextColor(p.OnSurface)
			}
			for _, child := range node.Children {
				renderYunIRNode(c, p, child, pathKey+"/"+child.Key, state, onAction)
			}
		})

	case "heading", "title":
		ui.Text(c.Key("ir-h-"+pathKey), label).FontSize(p.ScaledFont(16)).Bold().TextColor(p.OnSurface)

	case "text":
		ui.Text(c.Key("ir-t-"+pathKey), label).FontSize(p.ScaledFont(13)).TextColor(p.OnSurfaceVariant)

	case "kv", "station", "item":
		parts := make([]string, 0, 3)
		if label != "" {
			parts = append(parts, label)
		}
		if v := yunIRPropText(node.Props, "value"); v != "" {
			parts = append(parts, v)
		}
		if d := yunIRPropText(node.Props, "detail"); d != "" {
			parts = append(parts, d)
		}
		ui.Row(c.Key("ir-kv-" + pathKey)).FillWidth().Gap(p.ScaledSpace(8)).AlignItems(ui.Center).Children(func() {
			if len(parts) == 1 {
				ui.Text(c, parts[0]).FontSize(p.ScaledFont(13)).TextColor(p.OnSurface)
				return
			}
			if label != "" {
				ui.Text(c, label).FontSize(p.ScaledFont(13)).TextColor(p.OnSurfaceVariant)
			}
			if v := yunIRPropText(node.Props, "value"); v != "" {
				ui.Text(c, v).FontSize(p.ScaledFont(13)).Bold().TextColor(p.OnSurface)
			}
			if d := yunIRPropText(node.Props, "detail"); d != "" {
				ui.Text(c, d).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
			}
		})

	case "rule":
		HDivider(c.Key("ir-rule-"+pathKey), p)

	case "field":
		initial := yunIRPropString(node.Props, "value")
		if state != nil {
			if sv, ok := state[eventID]; ok {
				initial = sv
			}
		}
		store := getYunIRCtxStore(c.Raw())
		sig := store.stringSignal("ir-field-"+pathKey, initial)
		ui.Column(c.Key("ir-fwrap-" + pathKey)).FillWidth().Gap(p.ScaledSpace(4)).Children(func() {
			if label != "" {
				ui.Text(c, label).FontSize(p.ScaledFont(12)).Bold().TextColor(p.OnSurfaceVariant)
			}
			inp := realui.TextInput(sig)
			inp.Key("ir-field-" + pathKey)
			inp.Style(s.Width(s.Fill))
			if label != "" {
				inp.Placeholder(label)
			}
			inp.OnChange(func() {
				next := sig.Peek()
				if state != nil {
					state[eventID] = next
				}
				emit("change", next)
			})
		})

	case "switch", "toggle":
		checked := yunIRPropBool(node.Props, "checked")
		if state != nil {
			if sv, ok := state[eventID]; ok {
				if parsed, err := strconv.ParseBool(sv); err == nil {
					checked = parsed
				}
			}
		}
		ui.Row(c.Key("ir-swrow-" + pathKey)).FillWidth().Gap(p.ScaledSpace(12)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Grow(1).FontSize(p.ScaledFont(13)).TextColor(p.OnSurface)
			if ui.Switch(c.Key("ir-sw-"+pathKey), &checked).Label(label).Changed() {
				if state != nil {
					state[eventID] = strconv.FormatBool(checked)
				}
				emit("change", checked)
			}
		})

	case "slider":
		low, hasLow := yunIRPropFloat(node.Props, "min")
		if !hasLow {
			low = 0
		}
		high, hasHigh := yunIRPropFloat(node.Props, "max")
		if !hasHigh {
			high = 100
		}
		val, hasVal := yunIRPropFloat(node.Props, "numValue")
		if !hasVal {
			val, _ = yunIRPropFloat(node.Props, "value")
		}
		if state != nil {
			if sv, ok := state[eventID]; ok {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(sv), 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
					val = parsed
				}
			}
		}
		if val < low {
			val = low
		}
		if high > low && val > high {
			val = high
		}
		store := getYunIRCtxStore(c.Raw())
		sig := store.floatSignal("ir-slider-"+pathKey, val)
		ui.Column(c.Key("ir-slwrap-" + pathKey)).FillWidth().Gap(p.ScaledSpace(4)).Children(func() {
			if label != "" {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).Grow(1).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
					ui.Text(c, strconv.FormatFloat(val, 'f', -1, 64)).FontSize(p.ScaledFont(12)).Bold().TextColor(p.OnSurface)
				})
			}
			if high > low {
				sl := realui.Slider(sig, low, high)
				sl.Key("ir-slider-" + pathKey)
				sl.Style(s.Width(s.Fill))
				if label != "" {
					sl.Label(label)
				}
				first := true
				realui.Watch(sig.Get, func(next, _ float64) {
					if first {
						first = false
						return
					}
					if c.IsBuilding() {
						return
					}
					if state != nil {
						state[eventID] = strconv.FormatFloat(next, 'f', -1, 64)
					}
					emit("slide", float32(next))
				})
			}
		})

	case "button":
		btnLabel := yunIRPropString(node.Props, "label")
		if btnLabel == "" {
			btnLabel = "执行"
		}
		if PrimaryBtn(c.Key("ir-btn-"+pathKey), p, btnLabel).Clicked() {
			emit("click", node.Props["action"])
		}

	case "progress", "meter":
		var frac float64
		if nv, ok := yunIRPropFloat(node.Props, "numValue"); ok {
			frac = nv / 100.0
		} else if v, ok := yunIRPropFloat(node.Props, "value"); ok {
			frac = v
		}
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		ui.Column(c.Key("ir-prog-" + pathKey)).FillWidth().Gap(p.ScaledSpace(4)).Children(func() {
			if lbl := yunIRPropString(node.Props, "label"); lbl != "" {
				ui.Text(c, lbl).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
			}
			YunUIProgressBar(c, p, frac, p.Primary, 6)
		})

	default:
		// Restrained per-block fallback for unknown/incomplete IR nodes.
		ui.Box(c.Key("ir-unk-"+pathKey)).FillWidth().Padding(p.ScaledSpace(10), p.ScaledSpace(12)).Radius(p.EffStyle().ButtonRadius).Background(p.SurfaceContainer).Border(1, p.OutlineVariant).Children(func() {
			ui.Text(c, "Unsupported block: "+node.Type).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
		})
	}
}

func yunIRLabel(props map[string]any) string {
	if props == nil {
		return ""
	}
	if s := yunIRPropString(props, "text"); s != "" {
		return s
	}
	return yunIRPropText(props, "label")
}

func yunIRPropString(props map[string]any, key string) string {
	if props == nil {
		return ""
	}
	s, ok := props[key].(string)
	if !ok {
		return ""
	}
	return s
}

func yunIRPropText(props map[string]any, key string) string {
	if props == nil {
		return ""
	}
	v, ok := props[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func yunIRPropBool(props map[string]any, key string) bool {
	if props == nil {
		return false
	}
	b, ok := props[key].(bool)
	return ok && b
}

func yunIRPropFloat(props map[string]any, key string) (float64, bool) {
	if props == nil {
		return 0, false
	}
	v, ok := props[key]
	if !ok || v == nil {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return 0, false
		}
		return t, true
	case float32:
		f := float64(t)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}
