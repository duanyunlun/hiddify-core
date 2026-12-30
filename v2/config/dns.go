package config

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

var DEFAULT_DNS_TTL uint32 = 300

func clientDNSStrategy(dnsStrategy, ipv6Mode option.DomainStrategy) option.DomainStrategy {
	if dnsStrategy != option.DomainStrategy(C.DomainStrategyAsIS) && dnsStrategy != 0 {
		return dnsStrategy
	}
	return ipv6Mode
}

func resolverDNSStrategy(dnsStrategy, ipv6Mode option.DomainStrategy) option.DomainStrategy {
	s := clientDNSStrategy(dnsStrategy, ipv6Mode)
	switch s {
	case option.DomainStrategy(C.DomainStrategyIPv4Only):
		return option.DomainStrategy(C.DomainStrategyPreferIPv4)
	case option.DomainStrategy(C.DomainStrategyIPv6Only):
		return option.DomainStrategy(C.DomainStrategyPreferIPv6)
	default:
		return s
	}
}

func buildDNSServer(tag, rawAddr, detour string) option.DNSServerOptions {
	raw := strings.TrimSpace(rawAddr)
	if raw == "" || strings.EqualFold(raw, "local") {
		return option.DNSServerOptions{
			Type:    "local",
			Tag:     tag,
			Options: &option.LocalDNSServerOptions{},
		}
	}
	// Strip legacy suffixes / handle scheme-less IP addresses.
	if ip, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
		opts := &option.RemoteDNSServerOptions{
			DNSServerAddressOptions: option.DNSServerAddressOptions{
				Server:     ip.String(),
				ServerPort: 53,
			},
		}
		if detour != "" {
			setDialerDetour(&opts.DialerOptions, detour)
		}
		return option.DNSServerOptions{
			Type:    "udp",
			Tag:     tag,
			Options: opts,
		}
	}
	if !strings.Contains(raw, "://") {
		raw = "udp://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return option.DNSServerOptions{
			Type:    "local",
			Tag:     tag,
			Options: &option.LocalDNSServerOptions{},
		}
	}
	host := u.Hostname()
	var port uint16
	if p := u.Port(); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err == nil {
			port = uint16(n)
		}
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https", "h3":
		if port == 0 {
			port = 443
		}
		path := u.Path
		if path == "" {
			path = "/dns-query"
		}
		opts := &option.RemoteHTTPSDNSServerOptions{
			RemoteTLSDNSServerOptions: option.RemoteTLSDNSServerOptions{
				RemoteDNSServerOptions: option.RemoteDNSServerOptions{
					DNSServerAddressOptions: option.DNSServerAddressOptions{
						Server:     host,
						ServerPort: port,
					},
				},
			},
			Path: path,
		}
		if _, err := netip.ParseAddr(host); err != nil {
			opts.DomainResolver = &option.DomainResolveOptions{Server: DNSDirectTag}
		}
		if detour != "" {
			setDialerDetour(&opts.DialerOptions, detour)
		}
		srvType := "https"
		if scheme == "h3" {
			srvType = "h3"
		}
		return option.DNSServerOptions{Type: srvType, Tag: tag, Options: opts}
	case "tls":
		if port == 0 {
			port = 853
		}
		opts := &option.RemoteTLSDNSServerOptions{
			RemoteDNSServerOptions: option.RemoteDNSServerOptions{
				DNSServerAddressOptions: option.DNSServerAddressOptions{
					Server:     host,
					ServerPort: port,
				},
			},
		}
		if _, err := netip.ParseAddr(host); err != nil {
			opts.DomainResolver = &option.DomainResolveOptions{Server: DNSDirectTag}
		}
		if detour != "" {
			setDialerDetour(&opts.DialerOptions, detour)
		}
		return option.DNSServerOptions{Type: "tls", Tag: tag, Options: opts}
	case "tcp":
		if port == 0 {
			port = 53
		}
		opts := &option.RemoteDNSServerOptions{
			DNSServerAddressOptions: option.DNSServerAddressOptions{
				Server:     host,
				ServerPort: port,
			},
		}
		if _, err := netip.ParseAddr(host); err != nil {
			opts.DomainResolver = &option.DomainResolveOptions{Server: DNSDirectTag}
		}
		if detour != "" {
			setDialerDetour(&opts.DialerOptions, detour)
		}
		return option.DNSServerOptions{Type: "tcp", Tag: tag, Options: opts}
	default:
		if port == 0 {
			port = 53
		}
		opts := &option.RemoteDNSServerOptions{
			DNSServerAddressOptions: option.DNSServerAddressOptions{
				Server:     host,
				ServerPort: port,
			},
		}
		if detour != "" {
			setDialerDetour(&opts.DialerOptions, detour)
		}
		return option.DNSServerOptions{Type: "udp", Tag: tag, Options: opts}
	}
}

func setDns(options *option.Options, hopt *HiddifyOptions) error {
	directAddr := hopt.DirectDnsAddress
	if strings.TrimSpace(directAddr) == "" {
		directAddr = "223.5.5.5"
	}
	remoteAddr := hopt.RemoteDnsAddress
	if strings.TrimSpace(remoteAddr) == "" {
		remoteAddr = "https://1.1.1.1/dns-query"
	}

	servers := []option.DNSServerOptions{
		buildDNSServer(DNSDirectTag, directAddr, ""),
		buildDNSServer(DNSRemoteTag, remoteAddr, OutboundSelectTag),
		{
			Type:    "local",
			Tag:     DNSLocalTag,
			Options: &option.LocalDNSServerOptions{},
		},
	}

	if hopt.EnableFakeDNS {
		v4 := badoption.Prefix(netip.MustParsePrefix("198.18.0.0/15"))
		v6 := badoption.Prefix(netip.MustParsePrefix("fc00::/18"))
		servers = append(servers, option.DNSServerOptions{
			Type: "fakeip",
			Tag:  DNSFakeTag,
			Options: &option.FakeIPDNSServerOptions{
				Inet4Range: &v4,
				Inet6Range: &v6,
			},
		})
	}

	finalServer := DNSRemoteTag
	if hopt.DefaultOutbound == defaultOutboundDirect {
		finalServer = DNSDirectTag
	}

	dnsOpts := &option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{
			Servers: servers,
			Final:   finalServer,
			DNSClientOptions: option.DNSClientOptions{
				IndependentCache: hopt.IndependentDNSCache && !C.IsIos,
				Strategy:         clientDNSStrategy(hopt.RemoteDnsDomainStrategy, hopt.IPv6Mode),
			},
		},
	}
	options.DNS = dnsOpts
	return nil
}
