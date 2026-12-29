package hcore

import (
	"context"
	"sync"
	"time"

	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	G "github.com/sagernet/sing-box/protocol/group"
)

const (
	defaultURLTestURL     = "https://www.gstatic.com/generate_204"
	defaultURLTestTimeout = 5 * time.Second
	maxPingConcurrency    = 10
	timeoutDelay          = uint16(65535)
)

// pingEvent notifies proxy list and connectivity streams of selection or delay updates.
type pingEvent struct {
	priority bool
}

var pingObserver = newBroadcaster[pingEvent]()

func notifyPingUpdate(priority bool) {
	pingObserver.Publish(pingEvent{priority: priority})
}

func (h *HiddifyInstance) urlTestURL() string {
	if opt := h.HiddifyOptions.Load(); opt != nil && opt.ConnectionTestUrl != "" {
		return opt.ConnectionTestUrl
	}
	return defaultURLTestURL
}

func (h *HiddifyInstance) testTagsAsync(tags []string) {
	box, ctx := h.running()
	history := h.UrlTestHistory()
	if box == nil || ctx == nil || history == nil || len(tags) == 0 {
		return
	}
	testURL := h.urlTestURL()
	go func() {
		sem := make(chan struct{}, maxPingConcurrency)
		var wg sync.WaitGroup
		seen := make(map[string]struct{}, len(tags))
		for _, tag := range tags {
			if tag == "" {
				continue
			}
			if _, dup := seen[tag]; dup {
				continue
			}
			seen[tag] = struct{}{}
			detour, loaded := box.Outbound().Outbound(tag)
			if !loaded {
				continue
			}
			if group, isGroup := detour.(*G.URLTest); isGroup {
				wg.Add(1)
				sem <- struct{}{}
				go func(g *G.URLTest) {
					defer wg.Done()
					defer func() { <-sem }()
					_, _ = g.URLTest(ctx)
					notifyPingUpdate(false)
				}(group)
				continue
			}
			if !isProxyTag(tag) || detour.Type() == C.TypeDirect || detour.Type() == C.TypeBlock {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(t string, out adapter.Outbound) {
				defer wg.Done()
				defer func() { <-sem }()
				runSingleURLTest(ctx, history, testURL, t, out)
			}(tag, detour)
		}
		wg.Wait()
	}()
}

func runSingleURLTest(ctx context.Context, history *urltest.HistoryStorage, testURL, tag string, detour adapter.Outbound) {
	testCtx, cancel := context.WithTimeout(ctx, defaultURLTestTimeout)
	defer cancel()
	delay, err := urltest.URLTest(testCtx, testURL, detour)
	if err != nil {
		history.StoreURLTestHistory(tag, &adapter.URLTestHistory{
			Time:  time.Now(),
			Delay: timeoutDelay,
		})
	} else {
		history.StoreURLTestHistory(tag, &adapter.URLTestHistory{
			Time:  time.Now(),
			Delay: delay,
		})
	}
	notifyPingUpdate(false)
}

func (h *HiddifyInstance) triggerInitialURLTest() {
	box, _ := h.running()
	if box == nil {
		return
	}
	var tags []string
	if _, ok := box.Outbound().Outbound(config.OutboundURLTestTag); ok {
		tags = append(tags, config.OutboundURLTestTag)
	}
	if sel, ok := box.Outbound().Outbound(config.OutboundSelectTag); ok {
		if group, isGroup := sel.(adapter.OutboundGroup); isGroup {
			tags = append(tags, group.All()...)
		}
	}
	if len(tags) > 0 {
		h.testTagsAsync(tags)
	}
}
