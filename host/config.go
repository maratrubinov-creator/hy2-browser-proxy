package main

import (
	"errors"
	"fmt"
)

// Profile is the connection description sent by the extension.
type Profile struct {
	Type     string   `json:"type"` // "hysteria2" | "vless"
	Name     string   `json:"name,omitempty"`
	Server   string   `json:"server"`
	Port     int      `json:"port"`
	Password string   `json:"password,omitempty"` // hysteria2 auth
	UUID     string   `json:"uuid,omitempty"`     // vless
	Flow     string   `json:"flow,omitempty"`
	Security string   `json:"security,omitempty"` // vless: "none" | "tls" | "reality"
	SNI      string   `json:"sni,omitempty"`
	Insecure bool     `json:"insecure,omitempty"`
	ALPN     []string `json:"alpn,omitempty"`
	// hysteria2: password of the "salamander" obfuscation, if used.
	Obfs string `json:"obfs,omitempty"`
	// vless + reality / utls
	Fingerprint string `json:"fingerprint,omitempty"`
	PublicKey   string `json:"publicKey,omitempty"`
	ShortID     string `json:"shortId,omitempty"`
	// vless transport: "tcp" (default) | "ws"
	Transport  string `json:"transport,omitempty"`
	Path       string `json:"path,omitempty"`
	HostHeader string `json:"hostHeader,omitempty"`
}

// Listen describes the local inbound the browser will connect to.
type Listen struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (p Profile) validate() error {
	if p.Server == "" {
		return errors.New("server is empty")
	}
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("invalid port %d", p.Port)
	}
	switch p.Type {
	case "hysteria2":
		if p.Password == "" {
			return errors.New("hysteria2: password is empty")
		}
	case "vless":
		if p.UUID == "" {
			return errors.New("vless: uuid is empty")
		}
		switch p.Security {
		case "", "none", "tls":
		case "reality":
			if p.PublicKey == "" {
				return errors.New("vless/reality: publicKey is empty")
			}
		default:
			return fmt.Errorf("vless: unsupported security %q", p.Security)
		}
		switch p.Transport {
		case "", "tcp", "ws":
		default:
			return fmt.Errorf("vless: unsupported transport %q", p.Transport)
		}
	default:
		return fmt.Errorf("unsupported profile type %q", p.Type)
	}
	return nil
}

// BuildConfig renders a sing-box configuration: one authenticated "mixed"
// (SOCKS5+HTTP) inbound on loopback and a single outbound for the profile.
func BuildConfig(p Profile, l Listen) (map[string]any, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	var out map[string]any
	switch p.Type {
	case "hysteria2":
		out = hysteria2Outbound(p)
	case "vless":
		out = vlessOutbound(p)
	}
	return map[string]any{
		"log": map[string]any{"level": "warn"},
		"inbounds": []any{map[string]any{
			"type":        "mixed",
			"tag":         "in",
			"listen":      l.Host,
			"listen_port": l.Port,
			"users": []any{map[string]any{
				"username": l.Username,
				"password": l.Password,
			}},
		}},
		"outbounds": []any{out, map[string]any{"type": "direct", "tag": "direct"}},
		"route":     map[string]any{"final": "proxy"},
	}, nil
}

func hysteria2Outbound(p Profile) map[string]any {
	tls := map[string]any{"enabled": true}
	if p.SNI != "" {
		tls["server_name"] = p.SNI
	}
	if p.Insecure {
		tls["insecure"] = true
	}
	if len(p.ALPN) > 0 {
		tls["alpn"] = p.ALPN
	}
	out := map[string]any{
		"type":        "hysteria2",
		"tag":         "proxy",
		"server":      p.Server,
		"server_port": p.Port,
		"password":    p.Password,
		"tls":         tls,
	}
	if p.Obfs != "" {
		out["obfs"] = map[string]any{"type": "salamander", "password": p.Obfs}
	}
	return out
}

func vlessOutbound(p Profile) map[string]any {
	out := map[string]any{
		"type":        "vless",
		"tag":         "proxy",
		"server":      p.Server,
		"server_port": p.Port,
		"uuid":        p.UUID,
	}
	if p.Flow != "" {
		out["flow"] = p.Flow
	}
	if p.Security == "tls" || p.Security == "reality" {
		tls := map[string]any{"enabled": true}
		if p.SNI != "" {
			tls["server_name"] = p.SNI
		}
		if p.Insecure {
			tls["insecure"] = true
		}
		if len(p.ALPN) > 0 {
			tls["alpn"] = p.ALPN
		}
		fp := p.Fingerprint
		if p.Security == "reality" {
			if fp == "" {
				fp = "chrome" // reality requires uTLS
			}
			tls["reality"] = map[string]any{
				"enabled":    true,
				"public_key": p.PublicKey,
				"short_id":   p.ShortID,
			}
		}
		if fp != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
		}
		out["tls"] = tls
	}
	if p.Transport == "ws" {
		ws := map[string]any{"type": "ws"}
		if p.Path != "" {
			ws["path"] = p.Path
		}
		if p.HostHeader != "" {
			ws["headers"] = map[string]any{"Host": p.HostHeader}
		}
		out["transport"] = ws
	}
	return out
}
