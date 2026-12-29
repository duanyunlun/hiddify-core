package config

import (
	"context"

	"github.com/hiddify/hiddify-core/v2/linkparse"
)

// CountUsableProxies counts valid proxies parsed from a subscription body.
func CountUsableProxies(ctx context.Context, content []byte) (count int, known bool) {
	res, err := linkparse.Parse(ctx, content)
	if err != nil {
		return 0, true
	}
	return len(linkparse.UserProxyTags(res.Options)), true
}
