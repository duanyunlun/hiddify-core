package config

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// Compatibility constants kept minimal for hcore code that inspects outbound tags.
const (
	OutboundBypassTag         = "bypass §hide§"
	OutboundDirectFragmentTag = "direct-fragment §hide§"
)

func tunStackFor(stack string, isAndroid bool) string {
	switch strings.ToLower(strings.TrimSpace(stack)) {
	case "", "sing15", "auto", "go":
		return defaultTUNStack(isAndroid)
	case "system", "gvisor", "mixed":
		return strings.ToLower(strings.TrimSpace(stack))
	default:
		return defaultTUNStack(isAndroid)
	}
}

// TunStack normalizes a TUN stack string for official sing-box.
func TunStack(stack string) string {
	return tunStackFor(stack, C.IsAndroid)
}

// AutoRedirectAvailable reports whether auto_redirect can be attempted on this platform.
func AutoRedirectAvailable() bool {
	return false
}

// SetRouteFinal sets RouteOptions.Final in a sing-box 1.14/1.15 compatible way.
func SetRouteFinal(route *option.RouteOptions, tag string) {
	setRouteFinal(route, tag)
}

// SetRouteActionOutbound sets RouteActionOptions.Outbound in a sing-box 1.14/1.15 compatible way.
func SetRouteActionOutbound(opts *option.RouteActionOptions, tag string) {
	setRouteActionOutbound(opts, tag)
}

// SystemProxyTarget describes an inbound configured to set the system proxy.
type SystemProxyTarget struct {
	Address      string
	SupportSOCKS bool
}

// SystemProxyOf returns the target of the first inbound with set_system_proxy enabled.
func SystemProxyOf(options *option.Options) *SystemProxyTarget {
	if options == nil {
		return nil
	}
	for _, inb := range options.Inbounds {
		switch opts := inb.Options.(type) {
		case *option.HTTPMixedInboundOptions:
			if opts != nil && opts.SetSystemProxy {
				return &SystemProxyTarget{
					Address:      listenAddrPort(opts.ListenOptions),
					SupportSOCKS: inb.Type == C.TypeMixed,
				}
			}
		case option.HTTPMixedInboundOptions:
			if opts.SetSystemProxy {
				return &SystemProxyTarget{
					Address:      listenAddrPort(opts.ListenOptions),
					SupportSOCKS: inb.Type == C.TypeMixed,
				}
			}
		}
	}
	return nil
}

// TakeSystemProxy disables set_system_proxy on the inbound and returns its target
// so the user-session core can configure it instead of an elevated service.
func TakeSystemProxy(options *option.Options) *SystemProxyTarget {
	if options == nil {
		return nil
	}
	for i := range options.Inbounds {
		switch opts := options.Inbounds[i].Options.(type) {
		case *option.HTTPMixedInboundOptions:
			if opts != nil && opts.SetSystemProxy {
				target := &SystemProxyTarget{
					Address:      listenAddrPort(opts.ListenOptions),
					SupportSOCKS: options.Inbounds[i].Type == C.TypeMixed,
				}
				opts.SetSystemProxy = false
				return target
			}
		case option.HTTPMixedInboundOptions:
			if opts.SetSystemProxy {
				target := &SystemProxyTarget{
					Address:      listenAddrPort(opts.ListenOptions),
					SupportSOCKS: options.Inbounds[i].Type == C.TypeMixed,
				}
				opts.SetSystemProxy = false
				options.Inbounds[i].Options = opts
				return target
			}
		}
	}
	return nil
}

func listenAddrPort(l option.ListenOptions) string {
	host := "127.0.0.1"
	if l.Listen != nil {
		addr := netip.Addr(*l.Listen)
		if addr.IsValid() && !addr.IsUnspecified() {
			host = addr.String()
		}
	}
	return host + ":" + strconv.Itoa(int(l.ListenPort))
}

// AutoRedirectFailed reports whether err came from starting Linux auto_redirect on a TUN inbound.
func AutoRedirectFailed(options *option.Options, err error) bool {
	if options == nil || err == nil {
		return false
	}
	hasAuto := false
	for _, inb := range options.Inbounds {
		if opts, ok := inb.Options.(*option.TunInboundOptions); ok && opts != nil && opts.AutoRedirect {
			hasAuto = true
			break
		}
		if opts, ok := inb.Options.(option.TunInboundOptions); ok && opts.AutoRedirect {
			hasAuto = true
			break
		}
	}
	if !hasAuto {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "auto_redirect") || strings.Contains(msg, "auto-redirect") ||
		strings.Contains(msg, "nftables") || strings.Contains(msg, "iptables") ||
		strings.Contains(msg, "nfqueue")
}

// DropAutoRedirect turns off auto_redirect on all TUN inbounds.
func DropAutoRedirect(options *option.Options) {
	if options == nil {
		return
	}
	for i := range options.Inbounds {
		switch opts := options.Inbounds[i].Options.(type) {
		case *option.TunInboundOptions:
			if opts != nil {
				opts.AutoRedirect = false
			}
		case option.TunInboundOptions:
			opts.AutoRedirect = false
			options.Inbounds[i].Options = opts
		}
	}
}

// RouterModeError wraps an auto_redirect failure for router mode.
func RouterModeError(err error) error {
	return fmt.Errorf("router mode requires auto_redirect support: %w", err)
}

// KeepInItsPlace keeps raw configs valid without modifying them.
func KeepInItsPlace(_ context.Context, _ *option.Options) {}

var sensitiveJSONKeys = map[string]bool{
	"password":    true,
	"uuid":        true,
	"private_key": true,
	"public_key":  true,
	"short_id":    true,
	"secret":      true,
	"token":       true,
	"auth":        true,
	"auth_str":    true,
	"obfs":        true,
	"server":      true,
	"users":       true,
}

// SanitizeConfigJSON redacts credentials and server addresses before diagnostics export.
func SanitizeConfigJSON(content []byte) []byte {
	var data any
	if err := json.Unmarshal(content, &data); err != nil {
		return nil
	}
	redactJSONValue(data)
	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil
	}
	return out
}

func redactJSONValue(v any) {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			if sensitiveJSONKeys[strings.ToLower(k)] {
				if s, ok := val.(string); ok && s != "" {
					node[k] = "***"
					continue
				}
			}
			redactJSONValue(val)
		}
	case []any:
		for _, item := range node {
			redactJSONValue(item)
		}
	}
}
