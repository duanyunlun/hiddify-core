package config

import (
	"fmt"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"google.golang.org/protobuf/encoding/protojson"
)

// RouteRuleOptions is the app's rule list ("route-rule"), sent as the proto3 JSON of RouteRule.
type RouteRuleOptions struct {
	*RouteRule
}

func (r *RouteRuleOptions) UnmarshalJSON(content []byte) error {
	routeRule := &RouteRule{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(content, routeRule); err != nil {
		return fmt.Errorf("route-rule: %w", err)
	}
	r.RouteRule = routeRule
	return nil
}

func (r RouteRuleOptions) MarshalJSON() ([]byte, error) {
	if r.RouteRule == nil {
		return []byte("null"), nil
	}
	return protojson.Marshal(r.RouteRule)
}

type appRouteRules struct {
	region      string
	fakeDNS     bool
	blockQuic   bool
	hopt        *HiddifyOptions
	proxies     []string
	routeRules  []option.Rule
	dnsRules    []option.DNSRule
	ruleSets    []option.RuleSet
	outbounds   []option.Outbound
	tagByURL    map[string]string
	usedTags    map[string]bool
	tagByFilter map[string]string
	takenTags   map[string]bool
}

func buildAppRouteRules(hopt *HiddifyOptions, options *option.Options) *appRouteRules {
	b := &appRouteRules{
		region:      strings.ToLower(strings.TrimSpace(hopt.Region)),
		fakeDNS:     hopt.EnableFakeDNS,
		blockQuic:   hopt.BlockQuic,
		hopt:        hopt,
		proxies:     selectableProxies(options),
		tagByURL:    map[string]string{},
		usedTags:    map[string]bool{},
		tagByFilter: map[string]string{},
		takenTags:   map[string]bool{},
	}
	for _, out := range options.Outbounds {
		b.takenTags[out.Tag] = true
	}
	for _, end := range options.Endpoints {
		b.takenTags[end.Tag] = true
	}
	if hopt.RouteRule == nil || hopt.RouteRule.RouteRule == nil {
		return b
	}
	for _, rule := range sortedRules(hopt.RouteRule.GetRules()) {
		if rule.GetEnabled() {
			b.add(rule)
		}
	}
	return b
}

func sortedRules(rules []*Rule) []*Rule {
	sorted := append([]*Rule(nil), rules...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].GetListOrder() < sorted[j-1].GetListOrder(); j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	return sorted
}

func normalizeCIDRs(items []string) badoption.Listable[string] {
	var cidrs badoption.Listable[string]
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(item); err == nil {
			cidrs = append(cidrs, pfx.String())
		} else if addr, err := netip.ParseAddr(item); err == nil {
			cidrs = append(cidrs, netip.PrefixFrom(addr, addr.BitLen()).String())
		}
	}
	return cidrs
}

func (b *appRouteRules) add(rule *Rule) {
	var ruleSets, dnsRuleSets []string
	for _, u := range rule.GetRuleSets() {
		tag, ok := b.ruleSet(u)
		if !ok {
			continue
		}
		ruleSets = append(ruleSets, tag)
		if !isGeoIPRuleSet(u, tag) {
			dnsRuleSets = append(dnsRuleSets, tag)
		}
	}
	ports, portRanges := splitPorts(rule.GetPortRanges())
	sourcePorts, sourcePortRanges := splitPorts(rule.GetSourcePortRanges())
	raw := option.RawDefaultRule{
		Domain:          cleanList(rule.GetDomains()),
		DomainSuffix:    cleanList(rule.GetDomainSuffixes()),
		DomainKeyword:   cleanList(rule.GetDomainKeywords()),
		DomainRegex:     cleanRegexList(rule.GetDomainRegexes()),
		IPCIDR:          ruleIPCIDRs(rule.GetIpCidrs()),
		SourceIPCIDR:    ruleIPCIDRs(rule.GetSourceIpCidrs()),
		Port:            ports,
		PortRange:       portRanges,
		SourcePort:      sourcePorts,
		SourcePortRange: sourcePortRanges,
		ProcessName:     cleanList(rule.GetProcessNames()),
		ProcessPath:     cleanList(rule.GetProcessPaths()),
		PackageName:     cleanList(rule.GetPackageNames()),
		RuleSet:         ruleSets,
	}
	if rule.GetNetwork() != Network_all {
		raw.Network = []string{rule.GetNetwork().String()}
	}
	for _, protocol := range rule.GetProtocols() {
		raw.Protocol = append(raw.Protocol, protocol.String())
	}
	if len(rule.GetRuleSets()) > 0 && len(ruleSets) == 0 &&
		len(raw.Domain)+len(raw.DomainSuffix)+len(raw.DomainKeyword)+len(raw.DomainRegex)+len(raw.IPCIDR) == 0 {
		return
	}
	if !hasCondition(raw) {
		return
	}

	action := option.RuleAction{Action: C.RuleActionTypeRoute}
	switch rule.GetOutbound() {
	case Outbound_direct, Outbound_direct_with_fragment:
		setRouteActionOutbound(&action.RouteOptions, OutboundDirectTag)
	case Outbound_block:
		action = option.RuleAction{
			Action:        C.RuleActionTypeReject,
			RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault},
		}
	default:
		target := b.proxyOutbound(rule.GetProxyFilter())
		setRouteActionOutbound(&action.RouteOptions, target)
		if b.blockQuic {
			if quic, ok := quicOnly(raw); ok {
				b.routeRules = append(b.routeRules, rejectQuicRule(quic))
			}
		}
	}
	b.routeRules = append(b.routeRules, option.Rule{
		Type:           C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{RawDefaultRule: raw, RuleAction: action},
	})

	b.addDNSRule(rule, raw, dnsRuleSets)
}

func quicOnly(raw option.RawDefaultRule) (option.RawDefaultRule, bool) {
	if len(raw.Protocol) > 0 && !slices.Contains(raw.Protocol, C.ProtocolQUIC) {
		return raw, false
	}
	if len(raw.Network) > 0 && !slices.Contains(raw.Network, "udp") {
		return raw, false
	}
	raw.Protocol = []string{C.ProtocolQUIC}
	return raw, true
}

func rejectQuicRule(raw option.RawDefaultRule) option.Rule {
	return option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: raw,
			RuleAction: option.RuleAction{
				Action:        C.RuleActionTypeReject,
				RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault, NoDrop: true},
			},
		},
	}
}

func (b *appRouteRules) addDNSRule(rule *Rule, raw option.RawDefaultRule, dnsRuleSets []string) {
	if len(raw.Network) > 0 || len(raw.Protocol) > 0 || len(raw.Port) > 0 || len(raw.PortRange) > 0 ||
		len(raw.SourcePort) > 0 || len(raw.SourcePortRange) > 0 || len(raw.IPCIDR) > 0 || len(raw.SourceIPCIDR) > 0 {
		return
	}
	dnsRaw := option.RawDefaultDNSRule{
		Domain:        raw.Domain,
		DomainSuffix:  raw.DomainSuffix,
		DomainKeyword: raw.DomainKeyword,
		DomainRegex:   raw.DomainRegex,
		ProcessName:   raw.ProcessName,
		ProcessPath:   raw.ProcessPath,
		PackageName:   raw.PackageName,
		RuleSet:       dnsRuleSets,
	}
	if len(raw.RuleSet) > 0 && len(dnsRuleSets) == 0 {
		return
	}
	if len(dnsRaw.Domain)+len(dnsRaw.DomainSuffix)+len(dnsRaw.DomainKeyword)+len(dnsRaw.DomainRegex)+
		len(dnsRaw.ProcessName)+len(dnsRaw.ProcessPath)+len(dnsRaw.PackageName)+len(dnsRaw.RuleSet) == 0 {
		return
	}
	var action option.DNSRuleAction
	switch rule.GetOutbound() {
	case Outbound_direct, Outbound_direct_with_fragment:
		action = option.DNSRuleAction{
			Action: C.RuleActionTypeRoute,
			RouteOptions: option.DNSRouteActionOptions{
				Server: DNSDirectTag,
				AbstractDNSRouteActionOptions: option.AbstractDNSRouteActionOptions{
					Strategy:   clientDNSStrategy(b.hopt.DirectDnsDomainStrategy, b.hopt.IPv6Mode),
					RewriteTTL: &DEFAULT_DNS_TTL,
				},
			},
		}
	case Outbound_block:
		rcode := option.DNSRCode(5) // REFUSED
		action = option.DNSRuleAction{
			Action:            C.RuleActionTypePredefined,
			PredefinedOptions: option.DNSRouteActionPredefined{Rcode: &rcode},
		}
	default:
		if b.fakeDNS {
			fakeRaw := dnsRaw
			fakeRaw.QueryType = []option.DNSQueryType{option.DNSQueryType(1), option.DNSQueryType(28)}
			b.dnsRules = append(b.dnsRules, option.DNSRule{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultDNSRule{
					RawDefaultDNSRule: fakeRaw,
					DNSRuleAction: option.DNSRuleAction{
						Action: C.RuleActionTypeRoute,
						RouteOptions: option.DNSRouteActionOptions{
							Server: DNSFakeTag,
							AbstractDNSRouteActionOptions: option.AbstractDNSRouteActionOptions{
								DisableCache: true,
							},
						},
					},
				},
			})
		}
		action = option.DNSRuleAction{
			Action: C.RuleActionTypeRoute,
			RouteOptions: option.DNSRouteActionOptions{
				Server: DNSRemoteTag,
				AbstractDNSRouteActionOptions: option.AbstractDNSRouteActionOptions{
					Strategy: clientDNSStrategy(b.hopt.RemoteDnsDomainStrategy, b.hopt.IPv6Mode),
				},
			},
		}
	}
	b.dnsRules = append(b.dnsRules, option.DNSRule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultDNSRule{
			RawDefaultDNSRule: dnsRaw,
			DNSRuleAction:     action,
		},
	})
}

func selectableProxies(options *option.Options) []string {
	for _, out := range options.Outbounds {
		if out.Tag != OutboundSelectTag || out.Type != C.TypeSelector {
			continue
		}
		sel, ok := out.Options.(*option.SelectorOutboundOptions)
		if !ok {
			continue
		}
		var proxies []string
		for _, item := range sel.Outbounds {
			tag := selectorOutboundTag(item)
			if tag != OutboundURLTestTag && tag != OutboundRoundRobinTag {
				proxies = append(proxies, tag)
			}
		}
		return proxies
	}
	return nil
}

const ruleGroupMarker = "§rule-"

func ruleGroupTag(name string, n int) string {
	return name + " " + ruleGroupMarker + strconv.Itoa(n) + "§"
}

func IsRuleGroupTag(tag string) bool {
	return strings.Contains(tag, ruleGroupMarker)
}

func (b *appRouteRules) proxyOutbound(filter string) string {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return OutboundMainDetour
	}
	if tag, ok := b.tagByFilter[filter]; ok {
		return tag
	}
	tag := OutboundMainDetour
	if re, err := regexp.Compile("(?i)" + filter); err == nil {
		var members []string
		for _, proxy := range b.proxies {
			if re.MatchString(ChainTagDisplay(proxy)) {
				members = append(members, proxy)
			}
		}
		switch len(members) {
		case 0:
		case 1:
			tag = members[0]
		default:
			tag = b.addRuleGroup(filter, members)
		}
	}
	b.tagByFilter[filter] = tag
	return tag
}

func (b *appRouteRules) addRuleGroup(name string, members []string) string {
	n := 1
	for ; b.takenTags[ruleGroupTag(name, n)] || b.takenTags[ruleGroupTag(OutboundURLTestTag, n)]; n++ {
	}
	tag := ruleGroupTag(name, n)
	lowest := ruleGroupTag(OutboundURLTestTag, n)
	selectorTags := append([]string{lowest}, members...)
	defaultSelect := lowest
	if b.hopt.DefaultProxy == DefaultProxyFirst {
		defaultSelect = members[0]
	}

	testURL := strings.TrimSpace(b.hopt.ConnectionTestUrl)
	if testURL == "" {
		testURL = "http://cp.cloudflare.com/"
	}
	interval := b.hopt.URLTestInterval.Duration()
	if interval <= 0 {
		interval = 5 * time.Minute
	}

	b.takenTags[tag] = true
	b.takenTags[lowest] = true

	selOpts := &option.SelectorOutboundOptions{
		Outbounds: selectorOutbounds(selectorTags),
	}
	setSelectorDefault(selOpts, defaultSelect)

	b.outbounds = append(b.outbounds,
		option.Outbound{
			Type:    C.TypeSelector,
			Tag:     tag,
			Options: selOpts,
		},
		option.Outbound{
			Type: C.TypeURLTest,
			Tag:  lowest,
			Options: &option.URLTestOutboundOptions{
				Outbounds: selectorOutbounds(members),
				URL:       testURL,
				Interval:  badoption.Duration(interval),
				Tolerance: URLTestTolerance,
			},
		},
	)
	return tag
}

func isGeoIPRuleSet(rawURL, tag string) bool {
	lt := strings.ToLower(tag)
	lu := strings.ToLower(rawURL)
	return strings.Contains(lt, "geoip") ||
		strings.Contains(lu, "/geoip/") ||
		strings.Contains(lu, "geoip-") ||
		strings.Contains(lu, "geoip_")
}

func (b *appRouteRules) ruleSet(rawURL string) (string, bool) {
	u := strings.TrimSpace(rawURL)
	if strings.Contains(u, "{region}") {
		if b.region == "" || b.region == "other" {
			return "", false
		}
		u = strings.ReplaceAll(u, "{region}", b.region)
	}
	if u == "" {
		return "", false
	}
	if tag, ok := b.tagByURL[u]; ok {
		return tag, true
	}
	cleanPath := strings.SplitN(strings.SplitN(u, "?", 2)[0], "#", 2)[0]
	name := path.Base(cleanPath)
	format := C.RuleSetFormatBinary
	switch ext := path.Ext(name); ext {
	case ".json":
		format = C.RuleSetFormatSource
		name = strings.TrimSuffix(name, ext)
	case ".srs":
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" || name == "." || name == "/" {
		name = "rule-set"
	}
	dir := strings.ToLower(path.Base(path.Dir(cleanPath)))
	if (dir == "geosite" || dir == "geoip") && !strings.HasPrefix(strings.ToLower(name), dir+"-") {
		name = dir + "-" + name
	}
	tag := name
	for i := 2; b.usedTags[tag]; i++ {
		tag = name + "-" + strconv.Itoa(i)
	}
	b.usedTags[tag] = true
	b.tagByURL[u] = tag
	remote := option.RemoteRuleSet{
		URL:            u,
		UpdateInterval: badoption.Duration(5 * 24 * time.Hour),
	}
	setRemoteRuleSetDetour(&remote, OutboundSelectTag)
	b.ruleSets = append(b.ruleSets, option.RuleSet{
		Type:          C.RuleSetTypeRemote,
		Tag:           badoption.Listable[string]{tag},
		Format:        format,
		RemoteOptions: remote,
	})
	return tag, true
}

func splitPorts(values []string) (ports badoption.Listable[uint16], ranges badoption.Listable[string]) {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if strings.Contains(value, ":") {
			ranges = append(ranges, value)
		} else if port, err := strconv.ParseUint(value, 10, 16); err == nil {
			ports = append(ports, uint16(port))
		}
	}
	return
}

func cleanList(items []string) badoption.Listable[string] {
	var out badoption.Listable[string]
	for _, s := range items {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func cleanRegexList(items []string) badoption.Listable[string] {
	var out badoption.Listable[string]
	for _, s := range items {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, err := regexp.Compile(s); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func hasCondition(raw option.RawDefaultRule) bool {
	return len(raw.Domain)+len(raw.DomainSuffix)+len(raw.DomainKeyword)+len(raw.DomainRegex)+
		len(raw.IPCIDR)+len(raw.SourceIPCIDR)+len(raw.Port)+len(raw.PortRange)+len(raw.SourcePort)+
		len(raw.SourcePortRange)+len(raw.ProcessName)+len(raw.ProcessPath)+len(raw.PackageName)+
		len(raw.RuleSet)+len(raw.Network)+len(raw.Protocol) > 0
}
