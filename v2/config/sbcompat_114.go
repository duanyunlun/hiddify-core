//go:build !singbox_beta

package config

import (
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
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

func selectorOutboundTag(item string) string {
	return item
}

func ruleIPCIDRs(items []string) badoption.Listable[string] {
	return normalizeCIDRs(items)
}

func setSelectorDefault(opts *option.SelectorOutboundOptions, tag string) {
	opts.Default = tag
}

func setDialerDetour(d *option.DialerOptions, tag string) {
	d.Detour = tag
}

// defaultTUNStack picks a TUN stack that works without kernel loopback routing on Android.
// On sing-box 1.14, "mixed" uses the System TCP listener bound to 172.19.0.1, whose SYN-ACK
// replies are dropped by Android netd when the app package is excluded via addDisallowedApplication.
func defaultTUNStack(isAndroid bool) string {
	if isAndroid {
		return "gvisor"
	}
	return "mixed"
}
