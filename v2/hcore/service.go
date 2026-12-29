package hcore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/hiddify/hiddify-core/v2/config"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/libbox"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

var startInterruptGrace = 5 * time.Second

var errStartAbandoned = errors.New("the start did not give up when the stop asked it to")

// libboxCommandHandler satisfies libbox.CommandServerHandler for mobile/Apple VPN services.
type libboxCommandHandler struct{}

func (*libboxCommandHandler) ServiceStop() error                        { return nil }
func (*libboxCommandHandler) ServiceReload() error                      { return nil }
func (*libboxCommandHandler) GetSystemProxyStatus() (*libbox.SystemProxyStatus, error) {
	return &libbox.SystemProxyStatus{}, nil
}
func (*libboxCommandHandler) SetSystemProxyEnabled(bool) error { return nil }
func (*libboxCommandHandler) TriggerNativeCrash() error        { return nil }
func (*libboxCommandHandler) WriteDebugMessage(message string) {
	publishLog(LogLevel_DEBUG, LogType_SINGBOX, withoutLevelLabel(withoutColors(message)))
}
func (*libboxCommandHandler) ConnectSSHAgent() (int32, error) { return 0, errors.New("not supported") }

// runningService holds either a libbox.CommandServer (when a PlatformInterface is present)
// or a plain daemon.StartedService (desktop/CLI).
type runningService struct {
	started       *daemon.StartedService
	commandServer *libbox.CommandServer
}

// NewService creates and starts a sing-box service without a platform interface (desktop/CLI).
func NewService(ctx context.Context, options option.Options, stop <-chan struct{}) (*daemon.StartedService, error) {
	rs, err := newRunningService(ctx, options, nil, stop)
	if err != nil {
		return nil, err
	}
	return rs.started, nil
}

func newRunningService(ctx context.Context, options option.Options, platform libbox.PlatformInterface, stop <-chan struct{}) (*runningService, error) {
	if stop == nil {
		return buildRunningService(ctx, ctx, options, platform, nil)
	}
	type outcome struct {
		rs  *runningService
		err error
	}
	startCtx, cancel := context.WithCancel(ctx)
	static.startCancel.Store(&cancel)
	defer func() {
		static.startCancel.Store(nil)
	}()
	var abandoned atomic.Bool
	result := make(chan outcome, 1)
	go func() {
		defer config.DeferPanicToError("start/service", func(err error) {
			result <- outcome{nil, err}
		})
		rs, err := buildRunningService(ctx, startCtx, options, platform, &abandoned)
		result <- outcome{rs, err}
	}()
	select {
	case out := <-result:
		return out.rs, out.err
	case <-stop:
	}
	cancel()
	grace := time.NewTimer(startInterruptGrace)
	defer grace.Stop()
	select {
	case out := <-result:
		if out.rs != nil {
			closeRunningService(out.rs)
		}
		if out.err != nil {
			return nil, out.err
		}
		return nil, errStopped
	case <-grace.C:
		reportHang(fmt.Sprintf("it did not give up %s after a stop asked it to, and is left behind", startInterruptGrace), true)
		abandoned.Store(true)
		go func() {
			out := <-result
			Log(LogLevel_WARNING, LogType_CORE, "the start left behind has ended")
			if out.rs != nil {
				closeRunningService(out.rs)
			}
		}()
		return nil, errStartAbandoned
	}
}

func buildRunningService(serviceCtx, startCtx context.Context, options option.Options, platform libbox.PlatformInterface, abandoned *atomic.Bool) (*runningService, error) {
	watch := newStopwatch("start/service")
	content, err := options.MarshalJSONContext(serviceCtx)
	if err != nil {
		return nil, err
	}
	configStr := unsafe.String(unsafe.SliceData(content), len(content))
	watch.step("encoding the config")
	if abandoned != nil && abandoned.Load() {
		return nil, errStartAbandoned
	}

	if platform != nil {
		cs, err := libbox.NewCommandServer(&libboxCommandHandler{}, platform)
		if err != nil {
			return nil, err
		}
		if err := cs.StartOrReloadService(configStr, &libbox.OverrideOptions{}); err != nil {
			cs.CloseService()
			cs.Close()
			return nil, err
		}
		watch.step("starting libbox service")
		return &runningService{started: cs.StartedService, commandServer: cs}, nil
	}

	bopts := daemon.ServiceOptions{
		Context:     serviceCtx,
		Debug:       static.debug.Load(),
		LogMaxLines: 100,
		Handler:     &LogInterface{},
	}
	instance := daemon.NewStartedService(bopts)
	if err := instance.StartOrReloadService(startCtx, configStr, nil); err != nil {
		closeService(instance)
		return nil, err
	}
	watch.step("starting the inbounds, outbounds and services")
	return &runningService{started: instance}, nil
}

func closeRunningService(rs *runningService) error {
	if rs == nil {
		return nil
	}
	if rs.commandServer != nil {
		err := rs.commandServer.CloseService()
		rs.commandServer.Close()
		return err
	}
	return closeService(rs.started)
}

func closeService(ss *daemon.StartedService) error {
	if ss == nil {
		return nil
	}
	watch := newStopwatch("stop/service")
	slow := time.AfterFunc(3*time.Second, func() {
		const name = "data/goroutine-stop-slow.log"
		logTiming("stop/service: closing takes more than 3s, goroutines dumped to " + name)
		dumpGoroutinesToFile(filepath.Join(sWorkingPath, name))
	})
	defer slow.Stop()
	err := ss.CloseService()
	watch.step("closing the box (inbounds, outbounds, services)")
	ss.Close()
	watch.step("ending the observers")
	return err
}

func (h *HiddifyInstance) UrlTestHistory() *urltest.HistoryStorage {
	ctx := h.Context()
	if ctx == nil {
		return nil
	}
	return service.PtrFromContext[urltest.HistoryStorage](ctx)
}

func (h *HiddifyInstance) Box() *box.Box {
	ins := h.Instance()
	if ins == nil {
		return nil
	}
	return ins.Box()
}

func (h *HiddifyInstance) running() (*box.Box, context.Context) {
	ins := h.Instance()
	if ins == nil || ins.Box() == nil || ins.Context() == nil {
		return nil, nil
	}
	return ins.Box(), ins.Context()
}

func (h *HiddifyInstance) Instance() *daemon.Instance {
	ss := h.startedService.Load()
	if ss == nil {
		return nil
	}
	return ss.Instance()
}

func (h *HiddifyInstance) Context() context.Context {
	ins := h.Instance()
	if ins == nil {
		return nil
	}
	return ins.Context()
}

func (h *HiddifyInstance) TrafficManager() *trafficcontrol.Manager {
	ins := h.Instance()
	if ins == nil {
		return nil
	}
	return ins.TrafficManager()
}
