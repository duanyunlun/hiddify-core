package linkparse

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

// ParseLink converts a single proxy share URI into an official sing-box Outbound or Endpoint.
func ParseLink(raw string) (*option.Outbound, *option.Endpoint, bool, error) {
	raw = strings.TrimSpace(raw)
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return nil, nil, false, fmt.Errorf("unsupported line format")
	}
	scheme := strings.ToLower(raw[:idx])
	switch scheme {
	case "vless":
		out, err := parseVLESS(raw)
		return out, nil, true, err
	case "vmess":
		out, err := parseVMess(raw)
		return out, nil, true, err
	case "trojan":
		out, err := parseTrojan(raw)
		return out, nil, true, err
	case "ss":
		out, err := parseShadowsocks(raw)
		return out, nil, true, err
	case "hysteria2", "hy2":
		out, err := parseHysteria2(raw)
		return out, nil, true, err
	case "tuic":
		out, err := parseTUIC(raw)
		return out, nil, true, err
	case "anytls":
		out, err := parseAnyTLS(raw)
		return out, nil, true, err
	case "wireguard", "wg":
		ep, err := parseWireGuard(raw)
		return nil, ep, true, err
	case "socks", "socks5", "socks5h":
		out, err := parseSOCKS(raw)
		return out, nil, true, err
	case "http", "https":
		out, err := parseHTTP(raw, scheme == "https")
		return out, nil, true, err
	default:
		return nil, nil, false, fmt.Errorf("unsupported protocol scheme %q", scheme)
	}
}

func buildTLSFromQuery(q url.Values, defaultSNI string, defaultEnabled bool) *option.OutboundTLSOptions {
	security := strings.ToLower(q.Get("security"))
	enabled := defaultEnabled || security == "tls" || security == "reality" || security == "xtls"
	if !enabled {
		return nil
	}
	sni := firstNonEmpty(q.Get("sni"), q.Get("peer"), q.Get("serverName"), defaultSNI)
	tls := &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: sni,
		Insecure:   parseBoolLoose(firstNonEmpty(q.Get("allowInsecure"), q.Get("insecure"))),
	}
	if alpn := splitCSV(q.Get("alpn")); len(alpn) > 0 {
		tls.ALPN = alpn
	}
	if fp := q.Get("fp"); fp != "" {
		tls.UTLS = &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: fp,
		}
	}
	if security == "reality" || q.Get("pbk") != "" {
		tls.Reality = &option.OutboundRealityOptions{
			Enabled:   true,
			PublicKey: q.Get("pbk"),
			ShortID:   q.Get("sid"),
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

func buildTransportFromQuery(q url.Values) (*option.V2RayTransportOptions, error) {
	netType := strings.ToLower(firstNonEmpty(q.Get("type"), q.Get("net"), "tcp"))
	host := q.Get("host")
	path := firstNonEmpty(q.Get("path"), "/")
	switch netType {
	case "", "tcp", "raw", "none":
		return nil, nil
	case "ws", "websocket":
		ws := &option.V2RayWebsocketOptions{Path: path}
		if host != "" {
			ws.Headers = badoption.HTTPHeader{"Host": badoption.Listable[string]{host}}
		}
		if ed := q.Get("ed"); ed != "" {
			if n, err := strconv.ParseUint(ed, 10, 32); err == nil {
				ws.MaxEarlyData = uint32(n)
				ws.EarlyDataHeaderName = "Sec-WebSocket-Protocol"
			}
		}
		return &option.V2RayTransportOptions{
			Type:             C.V2RayTransportTypeWebsocket,
			WebsocketOptions: *ws,
		}, nil
	case "grpc":
		serviceName := firstNonEmpty(q.Get("serviceName"), q.Get("service_name"), q.Get("path"))
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeGRPC,
			GRPCOptions: option.V2RayGRPCOptions{
				ServiceName: serviceName,
			},
		}, nil
	case "httpupgrade":
		return &option.V2RayTransportOptions{
			Type: C.V2RayTransportTypeHTTPUpgrade,
			HTTPUpgradeOptions: option.V2RayHTTPUpgradeOptions{
				Host: host,
				Path: path,
			},
		}, nil
	case "http", "h2":
		h := option.V2RayHTTPOptions{Path: path}
		if host != "" {
			h.Host = splitCSV(host)
		}
		return &option.V2RayTransportOptions{
			Type:        C.V2RayTransportTypeHTTP,
			HTTPOptions: h,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported transport %q (not in official sing-box)", netType)
	}
}

func parseVLESS(raw string) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, err
	}
	uuid := u.User.Username()
	if uuid == "" {
		return nil, fmt.Errorf("missing vless uuid")
	}
	q := u.Query()
	transport, err := buildTransportFromQuery(q)
	if err != nil {
		return nil, err
	}
	opts := &option.VLESSOutboundOptions{
		ServerOptions: option.ServerOptions{
			Server:     u.Hostname(),
			ServerPort: port,
		},
		UUID:      uuid,
		Flow:      q.Get("flow"),
		Transport: transport,
		OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
			TLS: buildTLSFromQuery(q, u.Hostname(), false),
		},
	}
	if pe := q.Get("packetEncoding"); pe != "" {
		opts.PacketEncoding = &pe
	}
	tag := firstNonEmpty(unescapeTag(u.Fragment), u.Hostname())
	return &option.Outbound{
		Type:    C.TypeVLESS,
		Tag:     tag,
		Options: opts,
	}, nil
}

type vmessJSON struct {
	PS   string `json:"ps"`
	Add  string `json:"add"`
	Port any    `json:"port"`
	ID   string `json:"id"`
	Aid  any    `json:"aid"`
	Scy  string `json:"scy"`
	Net  string `json:"net"`
	Type string `json:"type"`
	Host string `json:"host"`
	Path string `json:"path"`
	TLS  string `json:"tls"`
	SNI  string `json:"sni"`
	Alpn string `json:"alpn"`
	FP   string `json:"fp"`
}

func parseVMess(raw string) (*option.Outbound, error) {
	body := strings.TrimPrefix(raw, "vmess://")
	if decoded, err := decodeBase64(strings.SplitN(body, "#", 2)[0]); err == nil && strings.HasPrefix(strings.TrimSpace(string(decoded)), "{") {
		var v vmessJSON
		if err := json.Unmarshal(decoded, &v); err != nil {
			return nil, fmt.Errorf("invalid vmess json: %w", err)
		}
		port, err := parsePort(anyToString(v.Port))
		if err != nil {
			return nil, err
		}
		aid, _ := strconv.Atoi(anyToString(v.Aid))
		q := url.Values{}
		q.Set("type", firstNonEmpty(v.Net, "tcp"))
		q.Set("host", v.Host)
		q.Set("path", v.Path)
		q.Set("sni", firstNonEmpty(v.SNI, v.Host, v.Add))
		q.Set("alpn", v.Alpn)
		q.Set("fp", v.FP)
		if strings.EqualFold(v.TLS, "tls") {
			q.Set("security", "tls")
		}
		transport, err := buildTransportFromQuery(q)
		if err != nil {
			return nil, err
		}
		scy := firstNonEmpty(v.Scy, "auto")
		return &option.Outbound{
			Type: C.TypeVMess,
			Tag:  firstNonEmpty(v.PS, v.Add),
			Options: &option.VMessOutboundOptions{
				ServerOptions: option.ServerOptions{
					Server:     v.Add,
					ServerPort: port,
				},
				UUID:      v.ID,
				Security:  scy,
				AlterId:   aid,
				Transport: transport,
				OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
					TLS: buildTLSFromQuery(q, v.Add, false),
				},
			},
		}, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, err
	}
	q := u.Query()
	transport, err := buildTransportFromQuery(q)
	if err != nil {
		return nil, err
	}
	return &option.Outbound{
		Type: C.TypeVMess,
		Tag:  firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: &option.VMessOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     u.Hostname(),
				ServerPort: port,
			},
			UUID:      u.User.Username(),
			Security:  firstNonEmpty(q.Get("encryption"), q.Get("security"), "auto"),
			Transport: transport,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: buildTLSFromQuery(q, u.Hostname(), false),
			},
		},
	}, nil
}

func parseTrojan(raw string) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, err
	}
	pass := u.User.Username()
	if p, hasP := u.User.Password(); hasP {
		pass = pass + ":" + p
	}
	q := u.Query()
	transport, err := buildTransportFromQuery(q)
	if err != nil {
		return nil, err
	}
	return &option.Outbound{
		Type: C.TypeTrojan,
		Tag:  firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: &option.TrojanOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     u.Hostname(),
				ServerPort: port,
			},
			Password:  pass,
			Transport: transport,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: buildTLSFromQuery(q, u.Hostname(), true),
			},
		},
	}, nil
}

func parseShadowsocks(raw string) (*option.Outbound, error) {
	tag := ""
	withoutScheme := strings.TrimPrefix(raw, "ss://")
	if idx := strings.IndexByte(withoutScheme, '#'); idx >= 0 {
		tag = unescapeTag(withoutScheme[idx+1:])
		withoutScheme = withoutScheme[:idx]
	}
	q := url.Values{}
	if idx := strings.IndexByte(withoutScheme, '?'); idx >= 0 {
		q, _ = url.ParseQuery(withoutScheme[idx+1:])
		withoutScheme = withoutScheme[:idx]
	}
	var method, password, server string
	var port uint16
	if at := strings.LastIndexByte(withoutScheme, '@'); at >= 0 {
		userInfo := withoutScheme[:at]
		hostPort := withoutScheme[at+1:]
		if decoded, err := decodeBase64(userInfo); err == nil {
			userInfo = string(decoded)
		} else {
			if u, err := url.QueryUnescape(userInfo); err == nil {
				userInfo = u
			}
		}
		parts := strings.SplitN(userInfo, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid ss credentials")
		}
		method, password = parts[0], parts[1]
		u, err := url.Parse("ss://" + hostPort)
		if err != nil {
			return nil, err
		}
		server = u.Hostname()
		port, err = parsePort(u.Port())
		if err != nil {
			return nil, err
		}
	} else {
		decoded, err := decodeBase64(withoutScheme)
		if err != nil {
			return nil, fmt.Errorf("invalid ss base64")
		}
		s := string(decoded)
		at := strings.LastIndexByte(s, '@')
		if at < 0 {
			return nil, fmt.Errorf("invalid ss format")
		}
		creds := strings.SplitN(s[:at], ":", 2)
		if len(creds) != 2 {
			return nil, fmt.Errorf("invalid ss credentials")
		}
		method, password = creds[0], creds[1]
		u, err := url.Parse("ss://" + s[at+1:])
		if err != nil {
			return nil, err
		}
		server = u.Hostname()
		port, err = parsePort(u.Port())
		if err != nil {
			return nil, err
		}
	}
	opts := &option.ShadowsocksOutboundOptions{
		ServerOptions: option.ServerOptions{
			Server:     server,
			ServerPort: port,
		},
		Method:   method,
		Password: password,
	}
	if pluginStr := q.Get("plugin"); pluginStr != "" {
		pp := strings.SplitN(pluginStr, ";", 2)
		opts.Plugin = pp[0]
		if opts.Plugin == "obfs-local" || opts.Plugin == "simple-obfs" {
			opts.Plugin = "obfs-local"
		}
		if len(pp) > 1 {
			opts.PluginOptions = pp[1]
		}
	}
	return &option.Outbound{
		Type:    C.TypeShadowsocks,
		Tag:     firstNonEmpty(tag, server),
		Options: opts,
	}, nil
}

func parseHysteria2(raw string) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(firstNonEmpty(u.Port(), "443"))
	if err != nil {
		return nil, err
	}
	pass := u.User.Username()
	if p, hasP := u.User.Password(); hasP {
		pass = pass + ":" + p
	}
	q := u.Query()
	opts := &option.Hysteria2OutboundOptions{
		ServerOptions: option.ServerOptions{
			Server:     u.Hostname(),
			ServerPort: port,
		},
		Password: pass,
		OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
			TLS: buildTLSFromQuery(q, u.Hostname(), true),
		},
	}
	if obfs := q.Get("obfs"); obfs != "" && obfs != "none" {
		opts.Obfs = &option.Hysteria2Obfs{
			Type:     obfs,
			Password: q.Get("obfs-password"),
		}
	}
	if up := q.Get("upmbps"); up != "" {
		if n, err := strconv.Atoi(up); err == nil {
			opts.UpMbps = n
		}
	}
	if down := q.Get("downmbps"); down != "" {
		if n, err := strconv.Atoi(down); err == nil {
			opts.DownMbps = n
		}
	}
	if mport := q.Get("mport"); mport != "" {
		opts.ServerPorts = splitCSV(strings.ReplaceAll(mport, "-", ":"))
	}
	return &option.Outbound{
		Type:    C.TypeHysteria2,
		Tag:     firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: opts,
	}, nil
}

func parseTUIC(raw string) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, err
	}
	password, _ := u.User.Password()
	q := u.Query()
	return &option.Outbound{
		Type: C.TypeTUIC,
		Tag:  firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: &option.TUICOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     u.Hostname(),
				ServerPort: port,
			},
			UUID:              u.User.Username(),
			Password:          password,
			CongestionControl: firstNonEmpty(q.Get("congestion_control"), "bbr"),
			UDPRelayMode:      firstNonEmpty(q.Get("udp_relay_mode"), "native"),
			ZeroRTTHandshake:  parseBoolLoose(q.Get("reduce_rtt")),
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: buildTLSFromQuery(q, u.Hostname(), true),
			},
		},
	}, nil
}

func parseAnyTLS(raw string) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(firstNonEmpty(u.Port(), "443"))
	if err != nil {
		return nil, err
	}
	pass := u.User.Username()
	if p, hasP := u.User.Password(); hasP {
		pass = pass + ":" + p
	}
	q := u.Query()
	return &option.Outbound{
		Type: C.TypeAnyTLS,
		Tag:  firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: &option.AnyTLSOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     u.Hostname(),
				ServerPort: port,
			},
			Password: pass,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: buildTLSFromQuery(q, u.Hostname(), true),
			},
		},
	}, nil
}

func parseWireGuard(raw string) (*option.Endpoint, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, err
	}
	privKey, err := url.QueryUnescape(u.User.Username())
	if err != nil {
		privKey = u.User.Username()
	}
	if privKey == "" {
		return nil, fmt.Errorf("missing wireguard private key")
	}
	q := u.Query()
	var addrs []netip.Prefix
	for _, a := range splitCSV(q.Get("address")) {
		if !strings.Contains(a, "/") {
			if ip, err := netip.ParseAddr(a); err == nil {
				addrs = append(addrs, netip.PrefixFrom(ip, ip.BitLen()))
			}
			continue
		}
		if pfx, err := netip.ParsePrefix(a); err == nil {
			addrs = append(addrs, pfx)
		}
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("missing wireguard address")
	}
	var reserved []uint8
	for _, r := range splitCSV(q.Get("reserved")) {
		if n, err := strconv.Atoi(r); err == nil && n >= 0 && n <= 255 {
			reserved = append(reserved, uint8(n))
		}
	}
	if len(reserved) == 0 && q.Get("reserved") != "" {
		if b, err := base64.StdEncoding.DecodeString(q.Get("reserved")); err == nil && len(b) == 3 {
			reserved = b
		}
	}
	peer := option.WireGuardPeer{
		Address:      u.Hostname(),
		Port:         port,
		PublicKey:    q.Get("publickey"),
		PreSharedKey: q.Get("presharedkey"),
		AllowedIPs: []netip.Prefix{
			netip.MustParsePrefix("0.0.0.0/0"),
			netip.MustParsePrefix("::/0"),
		},
		Reserved: reserved,
	}
	opts := &option.WireGuardEndpointOptions{
		Address:    addrs,
		PrivateKey: privKey,
		Peers:      []option.WireGuardPeer{peer},
	}
	if mtuStr := q.Get("mtu"); mtuStr != "" {
		if mtu, err := strconv.ParseUint(mtuStr, 10, 32); err == nil {
			opts.MTU = uint32(mtu)
		}
	}
	return &option.Endpoint{
		Type:    C.TypeWireGuard,
		Tag:     firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: opts,
	}, nil
}

func parseSOCKS(raw string) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, err
	}
	username := u.User.Username()
	password, _ := u.User.Password()
	return &option.Outbound{
		Type: C.TypeSOCKS,
		Tag:  firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: &option.SOCKSOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     u.Hostname(),
				ServerPort: port,
			},
			Version:  "5",
			Username: username,
			Password: password,
		},
	}, nil
}

func parseHTTP(raw string, useTLS bool) (*option.Outbound, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	defaultPort := "80"
	if useTLS {
		defaultPort = "443"
	}
	port, err := parsePort(firstNonEmpty(u.Port(), defaultPort))
	if err != nil {
		return nil, err
	}
	username := u.User.Username()
	password, _ := u.User.Password()
	opts := &option.HTTPOutboundOptions{
		ServerOptions: option.ServerOptions{
			Server:     u.Hostname(),
			ServerPort: port,
		},
		Username: username,
		Password: password,
	}
	if useTLS {
		opts.TLS = buildTLSFromQuery(u.Query(), u.Hostname(), true)
	}
	return &option.Outbound{
		Type:    C.TypeHTTP,
		Tag:     firstNonEmpty(unescapeTag(u.Fragment), u.Hostname()),
		Options: opts,
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func unescapeTag(raw string) string {
	if decoded, err := url.QueryUnescape(raw); err == nil {
		return strings.TrimSpace(decoded)
	}
	return strings.TrimSpace(raw)
}

func anyToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.Itoa(int(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}
