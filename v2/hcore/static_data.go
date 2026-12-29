package hcore

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/libbox"
	"github.com/sagernet/sing-box/log"
)

type HiddifyInstance struct {
	startedService            atomic.Pointer[daemon.StartedService]
	commandServer             atomic.Pointer[libbox.CommandServer]
	startCancel               atomic.Pointer[context.CancelFunc]
	HiddifyOptions            atomic.Pointer[config.HiddifyOptions]
	CoreLogFactory            log.Factory
	coreInfoObserver          *broadcaster[*CoreInfoResponse]
	CoreState                 CoreStates
	logObserver               *broadcaster[*LogMessage]
	systemInfoObserver        *broadcaster[*SystemInfo]
	outboundsInfoObserver     *broadcaster[*OutboundGroupList]
	mainOutboundsInfoObserver *broadcaster[*OutboundGroupList]
	lock                      sync.Mutex
	globalPlatformInterface   libbox.PlatformInterface
	previousStartRequest      *StartRequest
	debug                     atomic.Bool
	setupDebug                bool
	ListenPort                uint16
	BaseContext               context.Context
	logLevel                  atomic.Int32
}

var static = &HiddifyInstance{
	CoreState:                 CoreStates_STOPPED,
	coreInfoObserver:          newBroadcaster[*CoreInfoResponse](),
	logObserver:               newBroadcaster[*LogMessage](),
	systemInfoObserver:        newBroadcaster[*SystemInfo](),
	outboundsInfoObserver:     newBroadcaster[*OutboundGroupList](),
	mainOutboundsInfoObserver: newBroadcaster[*OutboundGroupList](),
}

func (h *HiddifyInstance) settings() *config.HiddifyOptions {
	current := h.HiddifyOptions.Load()
	if current == nil {
		return nil
	}
	settings := *current
	return &settings
}
