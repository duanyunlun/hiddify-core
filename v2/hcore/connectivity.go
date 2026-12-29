package hcore

import (
	"context"
	"time"

	"github.com/hiddify/hiddify-core/v2/config"
	sbox "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
)

const connectivityRecheck = 5 * time.Second

var running = []CoreStates{CoreStates_WAITING, CoreStates_STARTED, CoreStates_NO_AVAILABLE_PROXIES}

var watcher struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func startConnectivityWatcher() {
	stopConnectivityWatcher()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	watcher.cancel, watcher.done = cancel, done
	go func() {
		defer close(done)
		static.watchConnectivity(ctx)
	}()
}

func stopConnectivityWatcher() {
	if watcher.cancel == nil {
		return
	}
	watcher.cancel()
	<-watcher.done
	watcher.cancel, watcher.done = nil, nil
}

func (h *HiddifyInstance) watchConnectivity(ctx context.Context) {
	defer config.DeferPanicToError("connectivity", func(err error) {
		Log(LogLevel_ERROR, LogType_CORE, "connectivity watcher: ", err.Error())
	})
	changes := pingObserver.Subscribe(16)
	defer pingObserver.Unsubscribe(changes)
	ticker := time.NewTicker(connectivityRecheck)
	defer ticker.Stop()
	var told ConnectionInfo
	for {
		if ctx.Err() != nil {
			return
		}
		h.tellConnection(currentCoreState(), &told)
		select {
		case <-ctx.Done():
			return
		case _, ok := <-changes:
			if !ok {
				return
			}
		case <-ticker.C:
		}
	}
}

const (
	maxPing     = 65000
	timeoutPing = int32(timeoutDelay)
)

func pingAlive(delay int32) bool    { return delay > 0 && delay < maxPing }
func pingTimedOut(delay int32) bool { return delay >= maxPing }

func historyDelay(history *adapter.URLTestHistory) int32 {
	if history == nil {
		return 0
	}
	return int32(history.Delay)
}

func isProxyTag(tag string) bool {
	switch tag {
	case config.OutboundDirectTag, config.OutboundBypassTag, config.OutboundDirectFragmentTag:
		return false
	}
	return true
}

func isGroupTag(box *sbox.Box, tag string) bool {
	if out, ok := box.Outbound().Outbound(tag); ok {
		_, isGroup := out.(adapter.OutboundGroup)
		return isGroup
	}
	return false
}
