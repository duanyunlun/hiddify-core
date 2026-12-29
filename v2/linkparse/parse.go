package linkparse

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	SJ "github.com/sagernet/sing/common/json"
	"gopkg.in/yaml.v3"
)

// Parse parses sing-box JSON, Clash/Mihomo YAML, or base64/plain share links into official sing-box options.
func Parse(ctx context.Context, content []byte) (*Result, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return nil, ErrEmpty
	}
	if isHTML(trimmed) {
		return nil, ErrHTML
	}

	if opts, err := parseSingboxJSON(ctx, trimmed); err == nil {
		return &Result{Options: opts}, nil
	}

	if res, isClash, err := parseClashYAML(trimmed); isClash {
		if err != nil {
			return nil, err
		}
		return res, nil
	}

	return parseShareLinksText(string(trimmed))
}

func isHTML(content []byte) bool {
	head := bytes.ToLower(content)
	if len(head) > 512 {
		head = head[:512]
	}
	return bytes.HasPrefix(head, []byte("<!doctype html")) || bytes.HasPrefix(head, []byte("<html")) ||
		bytes.HasPrefix(head, []byte("<head")) || bytes.HasPrefix(head, []byte("<body")) ||
		(bytes.HasPrefix(head, []byte("<")) && bytes.Contains(head, []byte("<html")))
}

func parseSingboxJSON(ctx context.Context, content []byte) (*option.Options, error) {
	filtered := SJ.NewCommentFilter(bytes.NewReader(content))
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(filtered).Decode(&raw); err != nil {
		return nil, err
	}
	if _, hasOut := raw["outbounds"]; hasOut {
		var opts option.Options
		if err := opts.UnmarshalJSONContext(ctx, content); err != nil {
			return nil, err
		}
		if len(UserProxyTags(&opts)) == 0 {
			return nil, ErrNoProxies
		}
		return &opts, nil
	}
	if _, hasEnd := raw["endpoints"]; hasEnd {
		var opts option.Options
		if err := opts.UnmarshalJSONContext(ctx, content); err != nil {
			return nil, err
		}
		if len(UserProxyTags(&opts)) == 0 {
			return nil, ErrNoProxies
		}
		return &opts, nil
	}
	// Single outbound object.
	if _, hasType := raw["type"]; hasType {
		var out option.Outbound
		if err := out.UnmarshalJSONContext(ctx, content); err == nil && out.Type != "" && !IsBuiltinOutboundType(out.Type) {
			if out.Tag == "" {
				out.Tag = out.Type
			}
			return &option.Options{Outbounds: []option.Outbound{out}}, nil
		}
	}
	return nil, fmt.Errorf("not a sing-box config")
}

func parseShareLinksText(text string) (*Result, error) {
	decoded := tryDecodeBase64Subscription(text)
	lines := strings.Split(strings.ReplaceAll(decoded, "\r\n", "\n"), "\n")

	var outbounds []option.Outbound
	var endpoints []option.Endpoint
	var skipped []SkippedLink
	usedTags := make(map[string]int)

	n := 0
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		n++
		if out, ep, ok, err := ParseLink(line); err != nil {
			skipped = append(skipped, SkippedLink{
				Number: n,
				Name:   linkFragmentName(line),
				Reason: err.Error(),
			})
		} else if ok {
			if out != nil {
				out.Tag = uniqueTag(usedTags, out.Tag, out.Type)
				outbounds = append(outbounds, *out)
			}
			if ep != nil {
				ep.Tag = uniqueTag(usedTags, ep.Tag, ep.Type)
				endpoints = append(endpoints, *ep)
			}
		}
	}

	if len(outbounds) == 0 && len(endpoints) == 0 {
		if len(skipped) > 0 {
			return nil, fmt.Errorf("%w (first error: %s)", ErrNoProxies, skipped[0].String())
		}
		return nil, ErrNoProxies
	}
	return &Result{
		Options: &option.Options{
			Outbounds: outbounds,
			Endpoints: endpoints,
		},
		Skipped: skipped,
	}, nil
}

func tryDecodeBase64Subscription(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.Contains(trimmed, "://") {
		return trimmed
	}
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, trimmed)
	if decoded, err := decodeBase64(clean); err == nil && strings.Contains(string(decoded), "://") {
		return string(decoded)
	}
	return trimmed
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty base64")
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("invalid base64")
}

func parseClashYAML(content []byte) (*Result, bool, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(content, &doc); err != nil || doc == nil {
		return nil, false, nil
	}
	rawProxies, ok := doc["proxies"]
	if !ok {
		return nil, false, nil
	}
	items, ok := rawProxies.([]any)
	if !ok {
		return nil, true, fmt.Errorf("clash proxies field is not a list")
	}
	var outbounds []option.Outbound
	var endpoints []option.Endpoint
	var skipped []SkippedLink
	usedTags := make(map[string]int)

	for i, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			skipped = append(skipped, SkippedLink{Number: i + 1, Reason: "proxy entry is not a map"})
			continue
		}
		name := asString(m["name"])
		out, ep, err := parseClashProxy(m)
		if err != nil {
			skipped = append(skipped, SkippedLink{Number: i + 1, Name: name, Reason: err.Error()})
			continue
		}
		if out != nil {
			out.Tag = uniqueTag(usedTags, out.Tag, out.Type)
			outbounds = append(outbounds, *out)
		}
		if ep != nil {
			ep.Tag = uniqueTag(usedTags, ep.Tag, ep.Type)
			endpoints = append(endpoints, *ep)
		}
	}

	if len(outbounds) == 0 && len(endpoints) == 0 {
		if len(skipped) > 0 {
			return nil, true, fmt.Errorf("%w (first error: %s)", ErrNoProxies, skipped[0].String())
		}
		return nil, true, ErrNoProxies
	}
	return &Result{
		Options: &option.Options{
			Outbounds: outbounds,
			Endpoints: endpoints,
		},
		Skipped: skipped,
	}, true, nil
}

// IsBuiltinOutboundType reports sing-box routing/group outbound types that are not leaf proxy servers.
func IsBuiltinOutboundType(t string) bool {
	switch t {
	case C.TypeDirect, C.TypeBlock, C.TypeDNS, C.TypeSelector, C.TypeURLTest:
		return true
	}
	return false
}

// UserProxyTags returns tags of all leaf proxy outbounds and endpoints in opts.
func UserProxyTags(opts *option.Options) []string {
	if opts == nil {
		return nil
	}
	var tags []string
	for _, out := range opts.Outbounds {
		if out.Tag == "" || IsBuiltinOutboundType(out.Type) {
			continue
		}
		tags = append(tags, out.Tag)
	}
	for _, ep := range opts.Endpoints {
		if ep.Tag == "" {
			continue
		}
		tags = append(tags, ep.Tag)
	}
	return tags
}

func uniqueTag(used map[string]int, tag, fallback string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		tag = fallback
	}
	if tag == "" {
		tag = "proxy"
	}
	if count, exists := used[tag]; exists {
		used[tag] = count + 1
		return fmt.Sprintf("%s § %d", tag, count+1)
	}
	used[tag] = 1
	return tag
}

func linkFragmentName(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Fragment != "" {
		if decoded, err := url.QueryUnescape(u.Fragment); err == nil {
			return decoded
		}
		return u.Fragment
	}
	return ""
}

func parsePort(s string) (uint16, error) {
	if s == "" {
		return 0, fmt.Errorf("missing port")
	}
	p, err := strconv.ParseUint(s, 10, 16)
	if err != nil || p == 0 {
		return 0, fmt.Errorf("invalid port %q", s)
	}
	return uint16(p), nil
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseBoolLoose(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
