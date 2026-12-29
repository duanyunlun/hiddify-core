package config

import (
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

const (
	defaultOutboundDirect = "direct"
	defaultOutboundBlock  = "block"
)

func defaultOutbound(hopt *HiddifyOptions) string {
	if hopt.DefaultOutbound == defaultOutboundDirect {
		return OutboundDirectTag
	}
	return OutboundMainDetour
}

func appPortRule(hopt *HiddifyOptions) (option.Rule, bool) {
	if !hopt.EnableTun || hopt.AppProxyPort == 0 || hopt.AppProxySecret == "" {
		return option.Rule{}, false
	}
	act := option.RuleAction{Action: C.RuleActionTypeRoute}
	setRouteActionOutbound(&act.RouteOptions, OutboundMainDetour)
	return option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{Inbound: []string{InboundAppTag}},
			RuleAction:     act,
		},
	}, true
}

func blockUnmatchedRule(hopt *HiddifyOptions) (option.Rule, bool) {
	if hopt.DefaultOutbound != defaultOutboundBlock {
		return option.Rule{}, false
	}
	return option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RuleAction: option.RuleAction{
				Action:        C.RuleActionTypeReject,
				RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault, NoDrop: true},
			},
		},
	}, true
}
