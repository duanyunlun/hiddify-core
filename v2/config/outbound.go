package config

import (
	"fmt"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

const (
	URLTestTolerance uint16 = 50
)

func setOutbounds(options *option.Options, input *option.Options, hopt *HiddifyOptions) error {
	var userTags []string
	var userOutbounds []option.Outbound
	var userEndpoints []option.Endpoint

	seen := make(map[string]bool)
	for _, ep := range input.Endpoints {
		if ep.Tag == "" || seen[ep.Tag] {
			continue
		}
		seen[ep.Tag] = true
		userEndpoints = append(userEndpoints, ep)
		userTags = append(userTags, ep.Tag)
	}
	for _, out := range input.Outbounds {
		if out.Tag == "" || isPredefinedTag(out.Tag) || seen[out.Tag] {
			continue
		}
		if out.Type == C.TypeDirect || out.Type == C.TypeBlock || out.Type == C.TypeDNS ||
			out.Type == C.TypeSelector || out.Type == C.TypeURLTest {
			continue
		}
		seen[out.Tag] = true
		userOutbounds = append(userOutbounds, out)
		userTags = append(userTags, out.Tag)
	}

	if len(userTags) == 0 {
		return fmt.Errorf("%w: no usable proxy outbounds", ErrNoProxies)
	}

	directOut := option.Outbound{
		Type:    C.TypeDirect,
		Tag:     OutboundDirectTag,
		Options: &option.DirectOutboundOptions{},
	}

	testURL := strings.TrimSpace(hopt.ConnectionTestUrl)
	if testURL == "" {
		testURL = "http://cp.cloudflare.com/"
	}
	interval := hopt.URLTestInterval.Duration()
	if interval <= 0 {
		interval = 5 * time.Minute
	}

	var groups []option.Outbound
	selectorMembers := make([]string, 0, len(userTags)+1)
	defaultSelect := userTags[0]

	if len(userTags) > 1 {
		urlTestOpts := &option.URLTestOutboundOptions{
			Outbounds:                 selectorOutbounds(userTags),
			URL:                       testURL,
			Interval:                  badoption.Duration(interval),
			Tolerance:                 URLTestTolerance,
			InterruptExistConnections: false,
		}
		groups = append(groups, option.Outbound{
			Type:    C.TypeURLTest,
			Tag:     OutboundURLTestTag,
			Options: urlTestOpts,
		})
		selectorMembers = append(selectorMembers, OutboundURLTestTag)
		if hopt.DefaultProxy != DefaultProxyFirst {
			defaultSelect = OutboundURLTestTag
		}
	}
	selectorMembers = append(selectorMembers, userTags...)

	selOpts := &option.SelectorOutboundOptions{
		InterruptExistConnections: false,
	}
	// Populate outbounds via compat layer for sing-box v1.14 / v1.15.
	selOpts.Outbounds = selectorOutbounds(selectorMembers)
	setSelectorDefault(selOpts, defaultSelect)

	groups = append([]option.Outbound{{
		Type:    C.TypeSelector,
		Tag:     OutboundSelectTag,
		Options: selOpts,
	}}, groups...)

	options.Endpoints = userEndpoints
	options.Outbounds = append(groups, userOutbounds...)
	options.Outbounds = append(options.Outbounds, directOut)
	return nil
}

// isPlainDirect checks if an outbound is a direct outbound.
func isPlainDirect(out option.Outbound) bool {
	return out.Type == C.TypeDirect
}

// Keep reference helper unused warnings quiet if needed.
var _ = isPlainDirect
