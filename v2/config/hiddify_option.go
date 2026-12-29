package config

import (
	"fmt"
	reflect "reflect"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

const (
	DefaultProxyLowest = "lowest"
	DefaultProxyFirst  = "first"
)

type HiddifyOptions struct {
	EnableFullConfig bool   `json:"enable-full-config,omitempty" overridable:"true"`
	LogLevel         string `json:"log-level,omitempty"`
	LogLevelUntil    string `json:"log-level-until,omitempty"`
	LogLevelAfter    string `json:"log-level-after,omitempty"`
	LogFile          string `json:"log-file,omitempty"`
	EnableClashApi   bool   `json:"enable-clash-api,omitempty"`
	ClashApiPort     uint16 `json:"clash-api-port,omitempty"`
	ClashApiSecret   string `json:"web-secret,omitempty"`
	FindProcess      bool   `json:"find-process,omitempty"`
	Region           string `json:"region,omitempty"`
	BlockAds         bool   `json:"block-ads,omitempty" overridable:"true"`
	DefaultProxy     string `json:"default-proxy,omitempty" overridable:"true"`
	// RouteRule is the app's rule list ("route-rule"), sent as proto3 JSON of RouteRule.
	RouteRule *RouteRuleOptions `json:"route-rule,omitempty"`
	EnableNTP bool              `json:"enable-ntp"`

	DNSOptions
	InboundOptions
	URLTestOptions
	RouteOptions
}

type DNSOptions struct {
	RemoteDnsAddress        string                `json:"remote-dns-address,omitempty" overridable:"true"`
	RemoteDnsDomainStrategy option.DomainStrategy `json:"remote-dns-domain-strategy,omitempty" overridable:"true"`
	RemoteDnsOnly           bool                  `json:"remote-dns-only,omitempty"`
	DirectDnsAddress        string                `json:"direct-dns-address,omitempty" overridable:"true"`
	DirectDnsDomainStrategy option.DomainStrategy `json:"direct-dns-domain-strategy,omitempty" overridable:"true"`
	IndependentDNSCache     bool                  `json:"independent-dns-cache,omitempty"`
	EnableFakeDNS           bool                  `json:"enable-fake-dns,omitempty"`
}

type InboundOptions struct {
	EnableTun                 bool     `json:"enable-tun,omitempty"`
	EnableTunService          bool     `json:"enable-tun-service,omitempty"`
	SetSystemProxy            bool     `json:"set-system-proxy,omitempty"`
	DelegateSystemProxy       bool     `json:"delegate-system-proxy,omitempty"`
	MixedPort                 uint16   `json:"mixed-port,omitempty"`
	TProxyPort                uint16   `json:"tproxy-port,omitempty"`
	RedirectPort              uint16   `json:"redirect-port,omitempty"`
	DirectPort                uint16   `json:"direct-port,omitempty"`
	EnableMixedPort           *bool    `json:"enable-mixed-port,omitempty"`
	EnableTProxyPort          *bool    `json:"enable-tproxy-port,omitempty"`
	EnableRedirectPort        *bool    `json:"enable-redirect-port,omitempty"`
	EnableDirectPort          *bool    `json:"enable-direct-port,omitempty"`
	LanSharingPort            uint16   `json:"lan-sharing-port,omitempty"`
	ProxySecret               string   `json:"lan-sharing-password,omitempty"`
	LocalProxyAuth            bool     `json:"local-proxy-auth,omitempty"`
	LocalProxyInVpn           bool     `json:"local-proxy-in-vpn,omitempty"`
	AppProxyPort              uint16   `json:"app-proxy-port,omitempty"`
	AppProxySecret            string   `json:"app-proxy-secret,omitempty"`
	MTU                       uint32   `json:"mtu,omitempty"`
	StrictRoute               bool     `json:"strict-route,omitempty"`
	RouteExcludeAddress       []string `json:"route-exclude-address,omitempty"`
	TUNStack                  string   `json:"tun-implementation,omitempty"`
	AutoRedirect              bool     `json:"auto-redirect"`
	TunExcludeVirtualNetworks bool     `json:"tun-exclude-virtual-networks,omitempty"`
	RouterMode                bool     `json:"router-mode,omitempty"`
	KillSwitch                bool     `json:"kill-switch,omitempty"`
	KillSwitchAllowLAN        bool     `json:"kill-switch-allow-lan"`
	KillSwitchFirewall        bool     `json:"kill-switch-firewall"`
}

type URLTestOptions struct {
	ConnectionTestUrl string            `json:"connection-test-url,omitempty" overridable:"true"`
	URLTestInterval   DurationInSeconds `json:"url-test-interval,omitempty" overridable:"true"`
}

type RouteOptions struct {
	ResolveDestination     bool                  `json:"resolve-destination,omitempty"`
	IPv6Mode               option.DomainStrategy `json:"ipv6-mode,omitempty"`
	BypassLAN              bool                  `json:"bypass-lan,omitempty"`
	AllowConnectionFromLAN bool                  `json:"allow-connection-from-lan,omitempty"`
	BlockQuic              bool                  `json:"block-quic,omitempty"`
	DefaultOutbound        string                `json:"default-outbound,omitempty"`
}

func DefaultHiddifyOptions() *HiddifyOptions {
	enableMixed := true
	return &HiddifyOptions{
		EnableNTP: true,
		DNSOptions: DNSOptions{
			RemoteDnsAddress:        "https://1.1.1.1/dns-query",
			RemoteDnsDomainStrategy: option.DomainStrategy(C.DomainStrategyPreferIPv4),
			DirectDnsAddress:        "223.5.5.5",
			DirectDnsDomainStrategy: option.DomainStrategy(C.DomainStrategyPreferIPv4),
			IndependentDNSCache:     true,
			EnableFakeDNS:           false,
		},
		InboundOptions: InboundOptions{
			EnableTun:          false,
			EnableTunService:   false,
			SetSystemProxy:     false,
			MixedPort:          12334,
			EnableMixedPort:    &enableMixed,
			TProxyPort:         12335,
			RedirectPort:       12336,
			DirectPort:         12337,
			LanSharingPort:     12338,
			MTU:                9000,
			StrictRoute:        true,
			TUNStack:           "mixed",
			AutoRedirect:       false,
			KillSwitchAllowLAN: true,
			KillSwitchFirewall: true,
		},
		URLTestOptions: URLTestOptions{
			ConnectionTestUrl: "http://cp.cloudflare.com/",
			URLTestInterval:   DurationInSeconds(300),
		},
		RouteOptions: RouteOptions{
			ResolveDestination:     false,
			IPv6Mode:               option.DomainStrategy(C.DomainStrategyPreferIPv4),
			BypassLAN:              true,
			AllowConnectionFromLAN: false,
		},
		LogLevel:       "warn",
		LogFile:        "data/box.log",
		Region:         "cn",
		EnableClashApi: true,
		ClashApiPort:   16756,
		ClashApiSecret: "",
	}
}

func (o *HiddifyOptions) NormalizeTUNStack() string {
	switch strings.ToLower(strings.TrimSpace(o.TUNStack)) {
	case "system":
		return "system"
	case "gvisor":
		return "gvisor"
	case "mixed", "sing15", "":
		return "mixed"
	default:
		return "mixed"
	}
}

func setOverridableFields(v reflect.Value, t reflect.Type, overrides map[string]any) {
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)
		if fieldType.Tag.Get("overridable") == "true" {
			jsonTag := strings.Split(fieldType.Tag.Get("json"), ",")[0]
			if jsonTag == "" {
				continue
			}
			if overrideValue, ok := overrides[jsonTag]; ok {
				var parsedValue reflect.Value
				switch field.Kind() {
				case reflect.Bool:
					if boolVal, err := parseBool(overrideValue); err == nil {
						parsedValue = reflect.ValueOf(boolVal)
					}
				case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
					if intVal, err := parseInt(overrideValue); err == nil {
						parsedValue = reflect.ValueOf(intVal)
					}
				case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
					if uintVal, err := parseUint(overrideValue); err == nil {
						parsedValue = reflect.ValueOf(uintVal)
					}
				case reflect.String:
					if s, ok := overrideValue.(string); ok {
						parsedValue = reflect.ValueOf(s)
					}
				}
				if parsedValue.IsValid() && parsedValue.Type().AssignableTo(field.Type()) {
					field.Set(parsedValue)
				}
			}
		}
		if field.Kind() == reflect.Struct {
			jsonTag := strings.Split(fieldType.Tag.Get("json"), ",")[0]
			data := overrides
			if jsonTag != "" {
				raw, exists := overrides[jsonTag]
				if !exists || raw == nil {
					continue
				}
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				data = m
			}
			if data != nil {
				setOverridableFields(field, fieldType.Type, data)
			}
		}
	}
}

func parseBool(value any) (bool, error) {
	switch v := value.(type) {
	case string:
		return strconv.ParseBool(v)
	case bool:
		return v, nil
	}
	return false, fmt.Errorf("invalid bool value")
}

func parseInt(value any) (int64, error) {
	switch v := value.(type) {
	case string:
		return strconv.ParseInt(v, 10, 64)
	case int, int8, int16, int32, int64:
		return reflect.ValueOf(v).Int(), nil
	}
	return 0, fmt.Errorf("invalid int value")
}

func parseUint(value any) (uint64, error) {
	switch v := value.(type) {
	case string:
		return strconv.ParseUint(v, 10, 64)
	case uint, uint8, uint16, uint32, uint64:
		return reflect.ValueOf(v).Uint(), nil
	}
	return 0, fmt.Errorf("invalid uint value")
}

func GetOverridableHiddifyOptions(overrides map[string][]string) *HiddifyOptions {
	overrideHiddify := HiddifyOptions{}
	nestedOverrides := convertFlatToNested(overrides)
	v := reflect.ValueOf(&overrideHiddify).Elem()
	t := v.Type()
	setOverridableFields(v, t, nestedOverrides)
	return &overrideHiddify
}

func convertFlatToNested(overrides map[string][]string) map[string]any {
	nested := make(map[string]any)
	for key, value := range overrides {
		if len(value) == 0 {
			continue
		}
		keys := strings.Split(key, ".")
		current := nested
		for i, k := range keys {
			if i == len(keys)-1 {
				current[k] = value[0]
			} else {
				next, exists := current[k]
				if !exists {
					m := make(map[string]any)
					current[k] = m
					current = m
				} else if m, ok := next.(map[string]any); ok {
					current = m
				} else {
					m := make(map[string]any)
					current[k] = m
					current = m
				}
			}
		}
	}
	return nested
}
