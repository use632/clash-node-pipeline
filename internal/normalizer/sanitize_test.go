package normalizer

import (
	"testing"

	"github.com/use632/clash-node-pipeline/internal/model"
)

func TestNormalizeDropsUnsupportedAndInvalidProxies(t *testing.T) {
	in := []model.Node{
		{Name: "ok-vmess", Type: "vmess", Server: "a.example", Port: 443, Raw: map[string]any{"uuid": "u-1"}},
		{Name: "socks4-node", Type: "socks4", Server: "b.example", Port: 1080, Raw: map[string]any{}},
		{Name: "anytls-username", Type: "anytls", Server: "c.example", Port: 443, Raw: map[string]any{"username": "secret"}},
		{Name: "anytls-broken", Type: "anytls", Server: "d.example", Port: 443, Raw: map[string]any{}},
		{Name: "vless-no-uuid", Type: "vless", Server: "e.example", Port: 443, Raw: map[string]any{}},
		{Name: "alpn-string", Type: "vless", Server: "f.example", Port: 443, Raw: map[string]any{"uuid": "u-2", "alpn": "h2, http/1.1"}},
	}
	out, issues := Normalize(in)
	if len(issues) != 3 {
		t.Fatalf("expected 3 skip issues, got %d: %+v", len(issues), issues)
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 kept nodes, got %d: %+v", len(out), out)
	}
	byName := map[string]model.Node{}
	for _, n := range out {
		byName[n.Name] = n
	}
	if _, ok := byName["socks4-node"]; ok {
		t.Fatal("socks4 node must be dropped")
	}
	at, ok := byName["anytls-username"]
	if !ok {
		t.Fatal("anytls node with username secret should be salvaged")
	}
	if at.Raw["password"] != "secret" {
		t.Fatalf("expected username moved to password, got %#v", at.Raw)
	}
	if _, exists := at.Raw["username"]; exists {
		t.Fatalf("username should be removed after moving to password: %#v", at.Raw)
	}
	alpnNode, ok := byName["alpn-string"]
	if !ok {
		t.Fatal("alpn-string node should be kept")
	}
	alpn, ok := alpnNode.Raw["alpn"].([]string)
	if !ok || len(alpn) != 2 || alpn[0] != "h2" || alpn[1] != "http/1.1" {
		t.Fatalf("alpn should be normalized to []string{h2, http/1.1}, got %#v", alpnNode.Raw["alpn"])
	}
}
