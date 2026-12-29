//go:build singbox_beta

package config

import (
	"github.com/sagernet/sing-box/option"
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

func setSelectorDefault(opts *option.SelectorOutboundOptions, tag string) {
	opts.Default = option.OutboundReference{Tag: tag}
}

func setDialerDetour(d *option.DialerOptions, tag string) {
	d.Detour = tag
}
