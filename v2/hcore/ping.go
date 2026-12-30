package hcore

import (
	"context"
	"sync"
	"time"

	"github.com/hiddify/hiddify-core/v2/config"
	sbox "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
)

const (
	defaultURLTestURL     = "https://www.gstatic.com/generate_204"
	defaultURLTestTimeout = 5 * time.Second
	maxPingConcurrency    = 10
	// > maxPing (65000) so app & core treat it as timeout, while 65001 + tolerance (50) <= 65535
	// avoids uint16 wraparound in sing-box URLTestGroup.Select.
	timeoutDelay = uint16(65001)
)

type pingTarget struct {
	tag string
	out adapter.Outbound
}

type urlTestUpdater interface {
	PerformUpdateCheck()
}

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

func resolvePingTargets(box *sbox.Box, tags []string) ([]pingTarget, []urlTestUpdater) {
	queue := make([]string, len(tags))
	copy(queue, tags)
	visited := make(map[string]struct{}, len(tags))
	var targets []pingTarget
	var updaters []urlTestUpdater

	for len(queue) > 0 {
		tag := queue[0]
		queue = queue[1:]
		if tag == "" {
			continue
		}
		if _, seen := visited[tag]; seen {
			continue
		}
		visited[tag] = struct{}{}

		detour, loaded := box.Outbound().Outbound(tag)
		if !loaded {
			continue
		}
		if group, isGroup := detour.(adapter.OutboundGroup); isGroup {
			if updater, ok := detour.(urlTestUpdater); ok {
				updaters = append(updaters, updater)
			}
			queue = append(queue, group.All()...)
			continue
		}
		if !isProxyTag(tag) || detour.Type() == C.TypeDirect || detour.Type() == C.TypeBlock {
			continue
		}
		targets = append(targets, pingTarget{tag: tag, out: detour})
	}
	return targets, updaters
}

func (h *HiddifyInstance) testTagsAsync(tags []string) {
	box, ctx := h.running()
	history := h.UrlTestHistory()
	if box == nil || ctx == nil || history == nil || len(tags) == 0 {
		return
	}
	targets, updaters := resolvePingTargets(box, tags)
	if len(targets) == 0 && len(updaters) == 0 {
		return
	}
	testURL := h.urlTestURL()
	go func() {
		sem := make(chan struct{}, maxPingConcurrency)
		var wg sync.WaitGroup
		for _, target := range targets {
			wg.Add(1)
			sem <- struct{}{}
			go func(t pingTarget) {
				defer wg.Done()
				defer func() { <-sem }()
				runSingleURLTest(ctx, history, testURL, t.tag, t.out)
			}(target)
		}
		wg.Wait()
		for _, u := range updaters {
			u.PerformUpdateCheck()
		}
		notifyPingUpdate(true)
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
	if _, ok := box.Outbound().Outbound(config.OutboundSelectTag); ok {
		tags = []string{config.OutboundSelectTag}
	} else if _, ok := box.Outbound().Outbound(config.OutboundURLTestTag); ok {
		tags = []string{config.OutboundURLTestTag}
	}
	if len(tags) > 0 {
		h.testTagsAsync(tags)
	}
}
