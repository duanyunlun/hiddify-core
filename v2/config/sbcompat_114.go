//go:build !singbox_beta

package config

import (
	"github.com/sagernet/sing-box/option"
)

func setRouteFinal(route *option.RouteOptions, tag string) {
	route.Final = tag
}

func setRouteActionOutbound(opts *option.RouteActionOptions, tag string) {
	opts.Outbound = tag
}

func setRemoteRuleSetDetour(rs *option.RemoteRuleSet, tag string) {
	rs.DownloadDetour = tag
}

func selectorOutbounds(tags []string) []string {
	return tags
}

func setSelectorDefault(opts *option.SelectorOutboundOptions, tag string) {
	opts.Default = tag
}

func setDialerDetour(d *option.DialerOptions, tag string) {
	d.Detour = tag
}
