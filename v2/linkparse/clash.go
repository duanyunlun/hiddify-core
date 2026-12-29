package linkparse

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

func parseClashProxy(m map[string]any) (*option.Outbound, *option.Endpoint, error) {
	typ := strings.ToLower(asString(m["type"]))
	name := asString(m["name"])
	server := asString(m["server"])
	portVal := asInt(m["port"])
	if server == "" || portVal <= 0 || portVal > 65535 {
		return nil, nil, fmt.Errorf("missing server or invalid port")
	}
	port := uint16(portVal)
	srv := option.ServerOptions{Server: server, ServerPort: port}

	switch typ {
	case "vless":
		transport, err := clashTransport(m)
		if err != nil {
			return nil, nil, err
		}
		return &option.Outbound{
			Type: C.TypeVLESS,
			Tag:  firstNonEmpty(name, server),
			Options: &option.VLESSOutboundOptions{
				ServerOptions: srv,
				UUID:          asString(m["uuid"]),
				Flow:          asString(m["flow"]),
				Transport:     transport,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: clashTLS(m, server, false),
				},
			},
		}, nil, nil
	case "vmess":
		transport, err := clashTransport(m)
		if err != nil {
			return nil, nil, err
		}
		return &option.Outbound{
			Type: C.TypeVMess,
			Tag:  firstNonEmpty(name, server),
			Options: &option.VMessOutboundOptions{
				ServerOptions: srv,
				UUID:          asString(m["uuid"]),
				Security:      firstNonEmpty(asString(m["cipher"]), "auto"),
				AlterId:       asInt(m["alterId"]),
				Transport:     transport,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: clashTLS(m, server, false),
				},
			},
		}, nil, nil
	case "trojan":
		transport, err := clashTransport(m)
		if err != nil {
			return nil, nil, err
		}
		return &option.Outbound{
			Type: C.TypeTrojan,
			Tag:  firstNonEmpty(name, server),
			Options: &option.TrojanOutboundOptions{
				ServerOptions: srv,
				Password:      asString(m["password"]),
				Transport:     transport,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: clashTLS(m, server, true),
				},
			},
		}, nil, nil
	case "ss", "shadowsocks":
		opts := &option.ShadowsocksOutboundOptions{
			ServerOptions: srv,
			Method:        asString(m["cipher"]),
			Password:      asString(m["password"]),
		}
		if plugin := asString(m["plugin"]); plugin == "obfs" || plugin == "obfs-local" {
			opts.Plugin = "obfs-local"
			if po := asMap(m["plugin-opts"]); po != nil {
				var parts []string
				if mode := asString(po["mode"]); mode != "" {
					parts = append(parts, "obfs="+mode)
				}
				if host := asString(po["host"]); host != "" {
					parts = append(parts, "obfs-host="+host)
				}
				opts.PluginOptions = strings.Join(parts, ";")
			}
		}
		return &option.Outbound{
			Type:    C.TypeShadowsocks,
			Tag:     firstNonEmpty(name, server),
			Options: opts,
		}, nil, nil
	case "hysteria2", "hy2":
		opts := &option.Hysteria2OutboundOptions{
			ServerOptions: srv,
			Password:      asString(m["password"]),
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: clashTLS(m, server, true),
			},
		}
		if obfs := asString(m["obfs"]); obfs != "" && obfs != "none" {
			opts.Obfs = &option.Hysteria2Obfs{
				Type:     obfs,
				Password: asString(m["obfs-password"]),
			}
		}
		if ports := asString(m["ports"]); ports != "" {
			opts.ServerPorts = splitCSV(strings.ReplaceAll(ports, "-", ":"))
		}
		return &option.Outbound{
			Type:    C.TypeHysteria2,
			Tag:     firstNonEmpty(name, server),
			Options: opts,
		}, nil, nil
	case "tuic":
		return &option.Outbound{
			Type: C.TypeTUIC,
			Tag:  firstNonEmpty(name, server),
			Options: &option.TUICOutboundOptions{
				ServerOptions:     srv,
				UUID:              asString(m["uuid"]),
				Password:          asString(m["password"]),
				CongestionControl: firstNonEmpty(asString(m["congestion-controller"]), "bbr"),
				UDPRelayMode:      firstNonEmpty(asString(m["udp-relay-mode"]), "native"),
				ZeroRTTHandshake:  asBool(m["reduce-rtt"]),
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: clashTLS(m, server, true),
				},
			},
		}, nil, nil
	case "anytls":
		return &option.Outbound{
			Type: C.TypeAnyTLS,
			Tag:  firstNonEmpty(name, server),
			Options: &option.AnyTLSOutboundOptions{
				ServerOptions: srv,
				Password:      asString(m["password"]),
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: clashTLS(m, server, true),
				},
			},
		}, nil, nil
	case "wireguard":
		var addrs []netip.Prefix
		for _, raw := range []string{asString(m["ip"]), asString(m["ipv6"])} {
			if raw == "" {
				continue
			}
			if !strings.Contains(raw, "/") {
				if ip, err := netip.ParseAddr(raw); err == nil {
					addrs = append(addrs, netip.PrefixFrom(ip, ip.BitLen()))
				}
				continue
			}
			if pfx, err := netip.ParsePrefix(raw); err == nil {
				addrs = append(addrs, pfx)
			}
		}
		if len(addrs) == 0 {
			return nil, nil, fmt.Errorf("missing wireguard ip address")
		}
		var reserved []uint8
		if resList, ok := m["reserved"].([]any); ok {
			for _, item := range resList {
				n := asInt(item)
				if n >= 0 && n <= 255 {
					reserved = append(reserved, uint8(n))
				}
			}
		}
		return nil, &option.Endpoint{
			Type: C.TypeWireGuard,
			Tag:  firstNonEmpty(name, server),
			Options: &option.WireGuardEndpointOptions{
				Address:    addrs,
				PrivateKey: asString(m["private-key"]),
				MTU:        uint32(asInt(m["mtu"])),
				Peers: []option.WireGuardPeer{
					{
						Address:      server,
						Port:         port,
						PublicKey:    asString(m["public-key"]),
						PreSharedKey: asString(m["pre-shared-key"]),
						AllowedIPs: []netip.Prefix{
							netip.MustParsePrefix("0.0.0.0/0"),
							netip.MustParsePrefix("::/0"),
						},
						Reserved: reserved,
					},
				},
			},
		}, nil
	case "socks5":
		return &option.Outbound{
			Type: C.TypeSOCKS,
			Tag:  firstNonEmpty(name, server),
			Options: &option.SOCKSOutboundOptions{
				ServerOptions: srv,
				Version:       "5",
				Username:      asString(m["username"]),
				Password:      asString(m["password"]),
			},
		}, nil, nil
	case "http":
		opts := &option.HTTPOutboundOptions{
			ServerOptions: srv,
			Username:      asString(m["username"]),
			Password:      asString(m["password"]),
		}
		if asBool(m["tls"]) {
			opts.TLS = clashTLS(m, server, true)
		}
		return &option.Outbound{
			Type:    C.TypeHTTP,
			Tag:     firstNonEmpty(name, server),
			Options: opts,
		}, nil, nil
	default:
		return nil, nil, fmt.Errorf("unsupported clash proxy type %q", typ)
	}
}

func clashTLS(m map[string]any, defaultSNI string, defaultEnabled bool) *option.OutboundTLSOptions {
	enabled := defaultEnabled || asBool(m["tls"])
	realityOpts := asMap(m["reality-opts"])
	if !enabled && realityOpts == nil {
		return nil
	}
	tls := &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: firstNonEmpty(asString(m["servername"]), asString(m["sni"]), defaultSNI),
		Insecure:   asBool(m["skip-cert-verify"]),
		ALPN:       asStringSlice(m["alpn"]),
	}
	if fp := asString(m["client-fingerprint"]); fp != "" {
		tls.UTLS = &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: fp,
		}
	}
	if realityOpts != nil {
		tls.Reality = &option.OutboundRealityOptions{
			Enabled:   true,
			PublicKey: asString(realityOpts["public-key"]),
			ShortID:   asString(realityOpts["short-id"]),
		}
		if tls.UTLS == nil {
			tls.UTLS = &option.OutboundUTLSOptions{
				Enabled:     true,
				Fingerprint: "chrome",
			}
		}
	}
	return tls
}

func clashTransport(m map[string]any) (*option.V2RayTransportOptions, error) {
	network := strings.ToLower(firstNonEmpty(asString(m["network"]), "tcp"))
	switch network {
	case "", "tcp":
		return nil, nil
	case "ws":
		wsOpts := asMap(m["ws-opts"])
		opts := option.V2RayWebsocketOptions{Path: "/"}
		if wsOpts != nil {
			if p := asString(wsOpts["path"]); p != "" {
				opts.Path = p
			}
			if hdrs := asMap(wsOpts["headers"]); hdrs != nil {
				opts.Headers = make(badoption.HTTPHeader)
				for k, v := range hdrs {
					opts.Headers[k] = badoption.Listable[string]{asString(v)}
				}
			}
			if ed := asInt(wsOpts["max-early-data"]); ed > 0 {
				opts.MaxEarlyData = uint32(ed)
				opts.EarlyDataHeaderName = asString(wsOpts["early-data-header-name"])
			}
		}
		return &option.V2RayTransportOptions{
			Type:             C.V2RayTransportTypeWebsocket,
			WebsocketOptions: opts,
		}, nil
	case "grpc":
		grpcOpts := asMap(m["grpc-opts"])
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeGRPC,
			GRPCOptions: option.V2RayGRPCOptions{
				ServiceName: asString(grpcOpts["grpc-service-name"]),
			},
		}, nil
	case "h2", "http":
		h2Opts := asMap(m["h2-opts"])
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeHTTP,
			HTTPOptions: option.V2RayHTTPOptions{
				Host: asStringSlice(h2Opts["host"]),
				Path: firstNonEmpty(asString(h2Opts["path"]), "/"),
			},
		}, nil
	default:
		return nil, fmt.Errorf("unsupported clash network %q", network)
	}
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.Itoa(int(x))
	case bool:
		return strconv.FormatBool(x)
	default:
		return ""
	}
}

func asInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case uint64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return parseBoolLoose(x)
	case int:
		return x != 0
	default:
		return false
	}
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asStringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		var out []string
		for _, item := range x {
			if s := asString(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		return splitCSV(x)
	default:
		return nil
	}
}
