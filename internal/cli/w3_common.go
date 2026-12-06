package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"agent-bridge/internal/dashboard"
)

// Message is the schema-decoded representation of a protobuf message, keyed by
// proto field name.
type Message = map[string]any

// dashboardClient builds a DashboardService client from the resolved account.
func dashboardClient(opts Options) (*dashboard.Client, error) {
	gb, err := opts.client()
	if err != nil {
		return nil, err
	}
	return dashboard.NewClient(gb.RPC), nil
}

// readJSONObjectFile reads a JSON object from path, keeping numbers as
// json.Number so they can be passed to a wire.Schema encoder without losing
// integer precision.
func readJSONObjectFile(path string) (map[string]any, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("--file path must not be empty")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must contain a JSON object", path)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("%s has trailing data", path)
		}
		return nil, fmt.Errorf("%s has trailing data: %w", path, err)
	}
	return obj, nil
}

// printMap writes a map as sorted "key: value" lines. Nested maps and lists are
// flattened as key.sub and key[i].
func printMap(w io.Writer, m map[string]any) {
	for _, line := range flattenMap("", m) {
		fmt.Fprintln(w, line)
	}
}

func flattenMap(prefix string, m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		out = append(out, flattenValue(joinKey(prefix, k), m[k])...)
	}
	return out
}

func joinKey(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func flattenValue(key string, v any) []string {
	switch x := v.(type) {
	case map[string]any:
		return flattenMap(key, x)
	case []any:
		if len(x) == 0 {
			return []string{fmt.Sprintf("%s: []", key)}
		}
		var out []string
		for i, elem := range x {
			out = append(out, flattenValue(fmt.Sprintf("%s[%d]", key, i), elem)...)
		}
		return out
	default:
		return []string{fmt.Sprintf("%s: %v", key, x)}
	}
}
