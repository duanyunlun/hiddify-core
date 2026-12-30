package config

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/json/badoption"
)

const (
	DNSRemoteTag      = "dns-remote"
	DNSLocalTag       = "dns-local"
	DNSDirectTag      = "dns-direct"
	DNSFakeTag        = "dns-fake"
	DNSMultiDirectTag = "dns-direct"
	DNSMultiRemoteTag = "dns-remote"

	OutboundDirectTag     = "direct §hide§"
	OutboundSelectTag     = "select"
	OutboundURLTestTag    = "lowest"
	OutboundRoundRobinTag = "balance"
	OutboundMainDetour    = OutboundSelectTag

	InboundTUNTag        = "tun-in"
	InboundMixedTag      = "mixed-in"
	InboundLanSharingTag = "lan-sharing-in"
	InboundAppTag        = "app-in"
)

var PredefinedOutboundTags = []string{
	OutboundDirectTag,
	OutboundSelectTag,
	OutboundURLTestTag,
	OutboundRoundRobinTag,
}

const defaultRuleSetBaseURL = "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/sing/geo"

func BuildConfig(ctx context.Context, hopts *HiddifyOptions, inputOpt *ReadOptions) (*option.Options, error) {
	if hopts == nil {
		hopts = DefaultHiddifyOptions()
	}
	input, err := ReadSingOptions(ctx, inputOpt)
	if err != nil {
		return nil, err
	}

	var options option.Options
	if hopts.EnableFullConfig {
		options.Inbounds = input.Inbounds
		options.DNS = input.DNS
		options.Route = input.Route
	}

	setLog(&options, hopts)
	setExperimental(&options, hopts)
	setCertificateStore(&options, input, hopts)
	if err := setInbound(&options, hopts); err != nil {
		return nil, err
	}
	if err := setOutbounds(&options, input, hopts); err != nil {
		return nil, err
	}
	if err := setDns(&options, hopts); err != nil {
		return nil, err
	}
	if err := setRoutingOptions(&options, hopts); err != nil {
		return nil, err
	}
	return &options, nil
}

func setLog(options *option.Options, hopts *HiddifyOptions) {
	level := strings.TrimSpace(hopts.LogLevel)
	if level == "" {
		level = "warn"
	}
	options.Log = &option.LogOptions{
		Level:     level,
		Output:    hopts.LogFile,
		Timestamp: true,
	}
}

func setExperimental(options *option.Options, hopts *HiddifyOptions) {
	exp := &option.ExperimentalOptions{
		CacheFile: &option.CacheFileOptions{
			Enabled:     true,
			Path:        "data/cache.db",
			StoreFakeIP: hopts.EnableFakeDNS,
		},
	}
	if hopts.EnableClashApi {
		port := hopts.ClashApiPort
		if port == 0 {
			port = 16756
		}
		exp.ClashAPI = &option.ClashAPIOptions{
			ExternalController: fmt.Sprintf("127.0.0.1:%d", port),
			Secret:             hopts.ClashApiSecret,
		}
	}
	options.Experimental = exp
}

func setCertificateStore(options *option.Options, input *option.Options, hopts *HiddifyOptions) {
	if hopts.EnableFullConfig && input.Certificate != nil {
		options.Certificate = input.Certificate
		return
	}
	store := C.CertificateStoreChrome
	switch strings.ToLower(strings.TrimSpace(hopts.CertificateStore)) {
	case C.CertificateStoreSystem:
		store = C.CertificateStoreSystem
	case C.CertificateStoreMozilla:
		store = C.CertificateStoreMozilla
	}
	options.Certificate = &option.CertificateOptions{Store: store}
}

func setInbound(options *option.Options, hopts *HiddifyOptions) error {
	var inbounds []option.Inbound

	if hopts.EnableTun || hopts.EnableTunService {
		mtu := hopts.MTU
		if mtu == 0 {
			mtu = 9000
		}
		var exclude []netip.Prefix
		for _, raw := range hopts.RouteExcludeAddress {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			if pfx, err := netip.ParsePrefix(raw); err == nil {
				exclude = append(exclude, pfx)
			} else if ip, err := netip.ParseAddr(raw); err == nil {
				exclude = append(exclude, netip.PrefixFrom(ip, ip.BitLen()))
			}
		}
		tunOpts := &option.TunInboundOptions{
			MTU:                 mtu,
			Address:             TunAddresses,
			AutoRoute:           true,
			StrictRoute:         hopts.StrictRoute,
			Stack:               hoptTUNStack(hopts),
			RouteExcludeAddress: exclude,
		}
		if killSwitchFirewall(hopts) {
			tunOpts.InterfaceName = KillSwitchTunName
		}
		inbounds = append(inbounds, option.Inbound{
			Type:    C.TypeTun,
			Tag:     InboundTUNTag,
			Options: tunOpts,
		})
	}

	mixedEnabled := true
	if hopts.EnableMixedPort != nil {
		mixedEnabled = *hopts.EnableMixedPort
	}
	if (mixedEnabled && hopts.MixedPort > 0) || (!hopts.EnableTun && !hopts.EnableTunService) {
		port := hopts.MixedPort
		if port == 0 {
			port = 12334
		}
		listenAddr := badoption.Addr(netip.MustParseAddr("127.0.0.1"))
		mixedOpts := &option.HTTPMixedInboundOptions{
			ListenOptions: option.ListenOptions{
				Listen:     &listenAddr,
				ListenPort: port,
			},
			SetSystemProxy: hopts.SetSystemProxy && !hopts.DelegateSystemProxy,
		}
		if hopts.LocalProxyAuth && hopts.ProxySecret != "" {
			mixedOpts.Users = []auth.User{{Username: "hiddify", Password: hopts.ProxySecret}}
		}
		inbounds = append(inbounds, option.Inbound{
			Type:    C.TypeMixed,
			Tag:     InboundMixedTag,
			Options: mixedOpts,
		})
	}

	if hopts.AllowConnectionFromLAN && hopts.LanSharingPort > 0 {
		listenAddr := badoption.Addr(netip.MustParseAddr("0.0.0.0"))
		lanOpts := &option.HTTPMixedInboundOptions{
			ListenOptions: option.ListenOptions{
				Listen:     &listenAddr,
				ListenPort: hopts.LanSharingPort,
			},
		}
		if hopts.ProxySecret != "" {
			lanOpts.Users = []auth.User{{Username: "hiddify", Password: hopts.ProxySecret}}
		}
		inbounds = append(inbounds, option.Inbound{
			Type:    C.TypeMixed,
			Tag:     InboundLanSharingTag,
			Options: lanOpts,
		})
	}

	if hopts.EnableTun && hopts.AppProxyPort > 0 && hopts.AppProxySecret != "" {
		listenAddr := badoption.Addr(netip.MustParseAddr("127.0.0.1"))
		appOpts := &option.HTTPMixedInboundOptions{
			ListenOptions: option.ListenOptions{
				Listen:     &listenAddr,
				ListenPort: hopts.AppProxyPort,
			},
			Users: []auth.User{{Username: "hiddify", Password: hopts.AppProxySecret}},
		}
		inbounds = append(inbounds, option.Inbound{
			Type:    C.TypeMixed,
			Tag:     InboundAppTag,
			Options: appOpts,
		})
	}

	options.Inbounds = inbounds
	return nil
}

func hoptTUNStack(hopts *HiddifyOptions) string {
	return hopts.NormalizeTUNStack()
}

func lanBypassEnabled(hopts *HiddifyOptions, useAppRules bool) bool {
	if !useAppRules {
		return hopts.BypassLAN
	}
	for _, r := range hopts.RouteRule.GetRules() {
		if r.GetEnabled() && r.GetName() == "builtin:bypassLan" &&
			(r.GetOutbound() == Outbound_direct || r.GetOutbound() == Outbound_direct_with_fragment) {
			return true
		}
	}
	return false
}

func setRoutingOptions(options *option.Options, hopts *HiddifyOptions) error {
	var routeRules []option.Rule
	var rulesets []option.RuleSet

	useAppRules := hopts.RouteRule != nil && hopts.RouteRule.RouteRule != nil && len(hopts.RouteRule.GetRules()) > 0
	if hopts.IPv6Mode == option.DomainStrategy(C.DomainStrategyIPv4Only) {
		// Hijack DNS (including the IPv6 TUN gateway) before rejecting IPv6 traffic so JudgeFlow
		// refuses IPv6 immediately before the TCP handshake and apps fall back to IPv4.
		routeRules = append(routeRules, option.Rule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{
					Protocol: []string{C.ProtocolDNS},
				},
				RuleAction: option.RuleAction{
					Action: C.RuleActionTypeHijackDNS,
				},
			},
		})
		if lanBypassEnabled(hopts, useAppRules) {
			act := option.RuleAction{Action: C.RuleActionTypeRoute}
			setRouteActionOutbound(&act.RouteOptions, OutboundDirectTag)
			routeRules = append(routeRules, option.Rule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{
						IPVersion:   6,
						IPIsPrivate: true,
					},
					RuleAction: act,
				},
			})
		}
		routeRules = append(routeRules, option.Rule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{
					IPVersion: 6,
				},
				RuleAction: option.RuleAction{
					Action:        C.RuleActionTypeReject,
					RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault, NoDrop: true},
				},
			},
		})
	}

	// Sniff TLS/HTTP/QUIC domain names before evaluating domain rules (critical for TUN mode).
	routeRules = append(routeRules, option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RuleAction: option.RuleAction{
				Action: C.RuleActionTypeSniff,
			},
		},
	})

	// Hijack DNS traffic into sing-box's DNS router.
	routeRules = append(routeRules, option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{
				Protocol: []string{C.ProtocolDNS},
			},
			RuleAction: option.RuleAction{
				Action: C.RuleActionTypeHijackDNS,
			},
		},
	})

	if useAppRules {
		appRules := buildAppRouteRules(hopts, options)
		options.Outbounds = append(options.Outbounds, appRules.outbounds...)
		routeRules = append(routeRules, appRules.routeRules...)
		rulesets = append(rulesets, appRules.ruleSets...)
		if options.DNS != nil {
			options.DNS.Rules = append(options.DNS.Rules, appRules.dnsRules...)
		}
	} else {
		// Default blacklist mode when app sends no explicit RouteRule list:
		// private LAN -> direct, region geosite/geoip -> direct, optional ads -> block, final -> select.
		if hopts.BypassLAN {
			act := option.RuleAction{Action: C.RuleActionTypeRoute}
			setRouteActionOutbound(&act.RouteOptions, OutboundDirectTag)
			routeRules = append(routeRules, option.Rule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{IPIsPrivate: true},
					RuleAction:     act,
				},
			})
		}

		region := strings.ToLower(strings.TrimSpace(hoptRegion(hopts)))
		if region != "" && region != "other" {
			gsTag := "geosite-" + region
			giTag := "geoip-" + region
			gsRemote := option.RemoteRuleSet{
				URL:            fmt.Sprintf("%s/geosite/%s.srs", defaultRuleSetBaseURL, region),
				UpdateInterval: badoption.Duration(5 * 24 * time.Hour),
			}
			setRemoteRuleSetDetour(&gsRemote, OutboundSelectTag)
			giRemote := option.RemoteRuleSet{
				URL:            fmt.Sprintf("%s/geoip/%s.srs", defaultRuleSetBaseURL, region),
				UpdateInterval: badoption.Duration(5 * 24 * time.Hour),
			}
			setRemoteRuleSetDetour(&giRemote, OutboundSelectTag)
			rulesets = append(rulesets,
				option.RuleSet{Type: C.RuleSetTypeRemote, Tag: badoption.Listable[string]{gsTag}, Format: C.RuleSetFormatBinary, RemoteOptions: gsRemote},
				option.RuleSet{Type: C.RuleSetTypeRemote, Tag: badoption.Listable[string]{giTag}, Format: C.RuleSetFormatBinary, RemoteOptions: giRemote},
			)
			act := option.RuleAction{Action: C.RuleActionTypeRoute}
			setRouteActionOutbound(&act.RouteOptions, OutboundDirectTag)
			routeRules = append(routeRules, option.Rule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{RuleSet: []string{gsTag, giTag}},
					RuleAction:     act,
				},
			})
			if options.DNS != nil {
				options.DNS.Rules = append(options.DNS.Rules, option.DNSRule{
					Type: C.RuleTypeDefault,
					DefaultOptions: option.DefaultDNSRule{
						RawDefaultDNSRule: option.RawDefaultDNSRule{RuleSet: []string{gsTag}},
						DNSRuleAction: option.DNSRuleAction{
							Action: C.RuleActionTypeRoute,
							RouteOptions: option.DNSRouteActionOptions{
								Server: DNSDirectTag,
								AbstractDNSRouteActionOptions: option.AbstractDNSRouteActionOptions{
									Strategy:   clientDNSStrategy(hopts.DirectDnsDomainStrategy, hopts.IPv6Mode),
									RewriteTTL: &DEFAULT_DNS_TTL,
								},
							},
						},
					},
				})
			}
		}

		if hopts.BlockAds {
			adTag := "geosite-category-ads-all"
			adRemote := option.RemoteRuleSet{
				URL:            fmt.Sprintf("%s/geosite/category-ads-all.srs", defaultRuleSetBaseURL),
				UpdateInterval: badoption.Duration(5 * 24 * time.Hour),
			}
			setRemoteRuleSetDetour(&adRemote, OutboundSelectTag)
			rulesets = append(rulesets, option.RuleSet{
				Type: C.RuleSetTypeRemote, Tag: badoption.Listable[string]{adTag}, Format: C.RuleSetFormatBinary, RemoteOptions: adRemote,
			})
			routeRules = append(routeRules, option.Rule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{RuleSet: []string{adTag}},
					RuleAction: option.RuleAction{
						Action:        C.RuleActionTypeReject,
						RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault},
					},
				},
			})
		}
	}

	if rule, ok := blockUnmatchedRule(hopts); ok {
		if appRule, open := appPortRule(hopts); open {
			routeRules = append(routeRules, appRule)
		}
		routeRules = append(routeRules, rule)
	} else if hopts.BlockQuic && defaultOutbound(hopts) == OutboundMainDetour {
		routeRules = append(routeRules, rejectQuicRule(option.RawDefaultRule{Protocol: []string{C.ProtocolQUIC}}))
	}

	routeOpts := &option.RouteOptions{
		Rules:               routeRules,
		RuleSet:             rulesets,
		AutoDetectInterface: (!C.IsAndroid && !C.IsIos) && (hopts.EnableTun || hopts.EnableTunService),
		FindProcess:         hopts.FindProcess,
		DefaultDomainResolver: &option.DomainResolveOptions{
			Server:   DNSDirectTag,
			Strategy: resolverDNSStrategy(hopts.DirectDnsDomainStrategy, hopts.IPv6Mode),
		},
	}
	setRouteFinal(routeOpts, defaultOutbound(hopts))
	options.Route = routeOpts
	return nil
}

func hoptRegion(hopts *HiddifyOptions) string {
	if hopts.Region == "" {
		return "cn"
	}
	return hopts.Region
}
