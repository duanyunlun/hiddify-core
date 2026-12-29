package config

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/hiddify/hiddify-core/v2/linkparse"
	"github.com/sagernet/sing-box/option"
)

var (
	ErrEmptyContent = linkparse.ErrEmpty
	ErrHTMLContent  = linkparse.ErrHTML
	ErrNoProxies    = linkparse.ErrNoProxies
)

// SkippedLink describes a share link or proxy entry skipped during parsing.
type SkippedLink = linkparse.SkippedLink

// SkippedLinksReport collects entries skipped during Parse.
type SkippedLinksReport struct {
	Count       int
	FirstReason string
	Links       []SkippedLink
}

type skippedCtxKey struct{}

// WithSkippedLinks attaches a report collector to ctx.
func WithSkippedLinks(ctx context.Context, report *SkippedLinksReport) context.Context {
	return context.WithValue(ctx, skippedCtxKey{}, report)
}

func recordSkippedLinks(ctx context.Context, skipped []SkippedLink) {
	if len(skipped) == 0 {
		return
	}
	report, ok := ctx.Value(skippedCtxKey{}).(*SkippedLinksReport)
	if !ok || report == nil {
		return
	}
	report.Count += len(skipped)
	if report.FirstReason == "" {
		report.FirstReason = skipped[0].String()
	}
	for _, s := range skipped {
		if len(report.Links) >= 200 {
			break
		}
		report.Links = append(report.Links, s)
	}
}

func ReadContent(ctx context.Context, opt *ReadOptions) ([]byte, error) {
	if opt.Content == "" {
		contentBytes, err := os.ReadFile(opt.Path)
		if err != nil {
			return nil, err
		}
		opt.Content = string(contentBytes)
	}
	return []byte(opt.Content), nil
}

func ParseConfig(ctx context.Context, opt *ReadOptions, debug bool, configOpt *HiddifyOptions, fullConfig bool) (*option.Options, error) {
	content, err := ReadContent(ctx, opt)
	if err != nil {
		return nil, err
	}
	res, err := linkparse.Parse(ctx, content)
	if err != nil {
		return nil, err
	}
	recordSkippedLinks(ctx, res.Skipped)
	return res.Options, nil
}

func ParseConfigBytes(ctx context.Context, opt *ReadOptions, debug bool, configOpt *HiddifyOptions, fullConfig bool) ([]byte, error) {
	options, err := ParseConfig(ctx, opt, debug, configOpt, fullConfig)
	if err != nil {
		return nil, err
	}
	if len(UserProxyTags(options)) == 0 {
		return nil, ErrNoProxies
	}
	return options.MarshalJSONContext(ctx)
}

func UserProxyTags(opts *option.Options) []string {
	return linkparse.UserProxyTags(opts)
}

func isUserProxy(tag, typ string) bool {
	return tag != "" && !linkparse.IsBuiltinOutboundType(typ) && !isPredefinedTag(tag)
}

func isPredefinedTag(tag string) bool {
	for _, t := range PredefinedOutboundTags {
		if t == tag {
			return true
		}
	}
	return false
}

// ChainTagDisplay strips internal § markers from a tag for display and regex matching.
func ChainTagDisplay(tag string) string {
	if idx := strings.Index(tag, "§"); idx >= 0 {
		return strings.TrimSpace(tag[:idx])
	}
	return tag
}

// ParseConfigError is kept for callers checking parse errors.
func IsNoProxiesError(err error) bool {
	return errors.Is(err, ErrNoProxies)
}
