//go:build singbox_beta

package config

import (
	"net/netip"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

func setRouteFinal(route *option.RouteOptions, tag string) {
	route.Final = option.OutboundReference{Tag: tag}
}

func setRouteActionOutbound(opts *option.RouteActionOptions, tag string) {
	opts.Outbound = option.OutboundReference{Tag: tag}
}

func setRemoteRuleSetDetour(rs *option.RemoteRuleSet, tag string) {
	rs.DownloadDetour = option.OutboundReference{Tag: tag}
}

func selectorOutbounds(tags []string) []option.OutboundReference {
	refs := make([]option.OutboundReference, len(tags))
	for i, tag := range tags {
		refs[i] = option.OutboundReference{Tag: tag}
	}
	return refs
}

func selectorOutboundTag(item option.OutboundReference) string {
	return item.Tag
}

func ruleIPCIDRs(items []string) badoption.Listable[*badoption.Prefixable] {
	var cidrs badoption.Listable[*badoption.Prefixable]
	for _, s := range normalizeCIDRs(items) {
		if pfx, err := netip.ParsePrefix(s); err == nil {
			p := badoption.Prefixable(pfx)
			cidrs = append(cidrs, &p)
		}
	}
	return cidrs
}

func setSelectorDefault(opts *option.SelectorOutboundOptions, tag string) {
	opts.Default = option.OutboundReference{Tag: tag}
}

func setDialerDetour(d *option.DialerOptions, tag string) {
	d.Detour = option.OutboundReference{Tag: tag}
}

// defaultTUNStack leaves stack empty on sing-box 1.15 so sing-tun uses its pure-Go userspace
// TCP/IP stack (NewGo), which works on Android without a kernel TCP forwarder listener.
func defaultTUNStack(_ bool) string {
	return ""
}
