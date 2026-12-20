package normalizer

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/use632/clash-node-pipeline/internal/model"
)

var badNameChars = regexp.MustCompile(`[\r\n\t]+`)

// clashSupportedTypes lists proxy types that mihomo (used by Clash Verge,
// FlClash and this tool's own delay test) can parse. Nodes of any other type,
// most notably "socks4", make the whole generated config fail to load, so they
// must be dropped before output.
var clashSupportedTypes = map[string]bool{
	"ss": true, "ssr": true, "vmess": true, "vless": true, "trojan": true,
	"hysteria": true, "hysteria2": true, "tuic": true, "anytls": true,
	"http": true, "socks5": true, "snell": true, "wireguard": true,
	"ssh": true, "mieru": true,
}

// SupportsType reports whether a Clash/mihomo client can parse this type.
func SupportsType(typeName string) bool {
	return clashSupportedTypes[strings.ToLower(strings.TrimSpace(typeName))]
}

// sanitizeRaw repairs common shape problems in YAML-sourced proxies that would
// otherwise make mihomo reject the entire config (e.g. alpn given as a plain
// string instead of a list).
func sanitizeRaw(raw map[string]any) {
	v, ok := raw["alpn"]
	if !ok {
		return
	}
	switch t := v.(type) {
	case string:
		var parts []string
		for _, p := range strings.Split(t, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
		if len(parts) == 0 {
			delete(raw, "alpn")
		} else {
			raw["alpn"] = parts
		}
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		if len(parts) == 0 {
			delete(raw, "alpn")
		} else {
			raw["alpn"] = parts
		}
	case []string:
		// already the expected shape
	default:
		delete(raw, "alpn")
	}
}

func nonEmptyString(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// missingRequiredField checks the fields mihomo requires for each proxy type.
// A single malformed proxy would make the whole subscription unloadable.
func missingRequiredField(n model.Node) string {
	switch n.Type {
	case "anytls", "trojan", "hysteria2":
		if nonEmptyString(n.Raw["password"]) == "" {
			return "missing password"
		}
	case "ss":
		if nonEmptyString(n.Raw["cipher"]) == "" {
			return "missing cipher"
		}
		if nonEmptyString(n.Raw["password"]) == "" {
			return "missing password"
		}
	case "vmess", "vless":
		if nonEmptyString(n.Raw["uuid"]) == "" {
			return "missing uuid"
		}
	case "snell":
		if nonEmptyString(n.Raw["psk"]) == "" {
			return "missing psk"
		}
	case "wireguard":
		if nonEmptyString(n.Raw["private-key"]) == "" && nonEmptyString(n.Raw["private_key"]) == "" {
			return "missing private-key"
		}
	}
	return ""
}

func Normalize(nodes []model.Node) ([]model.Node, []model.ParseIssue) {
	var out []model.Node
	var issues []model.ParseIssue
	nameCount := map[string]int{}
	regionCount := map[string]int{}
	for _, n := range nodes {
		n.Type = strings.ToLower(strings.TrimSpace(n.Type))
		n.Server = strings.TrimSpace(n.Server)
		if n.Raw == nil {
			n.Raw = map[string]any{}
		}
		if n.Type == "" || n.Server == "" || n.Port <= 0 || n.Port > 65535 {
			issues = append(issues, model.ParseIssue{Source: n.Source, Err: fmt.Sprintf("invalid node name=%q type=%q server=%q port=%d", n.Name, n.Type, n.Server, n.Port)})
			continue
		}
		if !SupportsType(n.Type) {
			issues = append(issues, model.ParseIssue{Source: n.Source, Err: fmt.Sprintf("unsupported Clash/Mihomo proxy type %q, skipped: name=%q server=%q port=%d", n.Type, n.Name, n.Server, n.Port)})
			continue
		}
		// Some feeds encode an AnyTLS secret as a bare userinfo ("username");
		// mihomo expects it under "password".
		if n.Type == "anytls" && nonEmptyString(n.Raw["password"]) == "" {
			if u := nonEmptyString(n.Raw["username"]); u != "" {
				n.Raw["password"] = u
				delete(n.Raw, "username")
			}
		}
		sanitizeRaw(n.Raw)
		if reason := missingRequiredField(n); reason != "" {
			issues = append(issues, model.ParseIssue{Source: n.Source, Err: fmt.Sprintf("invalid %s node %q: %s, skipped", n.Type, n.Name, reason)})
			continue
		}
		base := cleanName(n.Name)
		if base == "" {
			region := guessRegion(n)
			regionCount[region]++
			base = fmt.Sprintf("%s-%02d", region, regionCount[region])
		}
		nameCount[base]++
		if nameCount[base] > 1 {
			n.Name = fmt.Sprintf("%s-%02d", base, nameCount[base])
		} else {
			n.Name = base
		}
		n.Raw["name"] = n.Name
		n.Raw["type"] = n.Type
		n.Raw["server"] = n.Server
		n.Raw["port"] = n.Port
		out = append(out, n)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, issues
}

func cleanName(s string) string {
	s = strings.TrimSpace(s)
	s = badNameChars.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > 80 {
		runes := []rune(s)
		s = string(runes[:80])
	}
	return s
}

func guessRegion(n model.Node) string {
	text := strings.ToLower(n.Name + " " + n.Server)
	switch {
	case strings.Contains(text, "hong") || strings.Contains(text, "hk") || strings.Contains(text, "香港"):
		return "香港"
	case strings.Contains(text, "jp") || strings.Contains(text, "japan") || strings.Contains(text, "日本"):
		return "日本"
	case strings.Contains(text, "sg") || strings.Contains(text, "singapore") || strings.Contains(text, "新加坡"):
		return "新加坡"
	case strings.Contains(text, "us") || strings.Contains(text, "usa") || strings.Contains(text, "america") || strings.Contains(text, "美国"):
		return "美国"
	case strings.Contains(text, "tw") || strings.Contains(text, "taiwan") || strings.Contains(text, "台湾"):
		return "台湾"
	default:
		return "未知"
	}
}
