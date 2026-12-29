package hcore

import (
	"sync/atomic"

	"github.com/hiddify/hiddify-core/v2/config"
	sbox "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/experimental/libbox"
)

type ConnectionInfo struct {
	State    CoreStates
	Delay    int32
	Proxy    string
	Group    string
	Type     string
	Country  string
	Insecure bool
	Hop      string
}

var connectionHandler atomic.Pointer[func(ConnectionInfo)]

func SetConnectionHandler(handler func(ConnectionInfo)) {
	if handler == nil {
		connectionHandler.Store(nil)
		return
	}
	connectionHandler.Store(&handler)
}

var readConnection = (*HiddifyInstance).connectionInfo

func (h *HiddifyInstance) tellConnection(state CoreStates, last *ConnectionInfo) {
	handler := connectionHandler.Load()
	if handler == nil {
		return
	}
	info := readConnection(h, *last)
	info.State = state
	if info == *last {
		return
	}
	*last = info
	(*handler)(info)
}

func (h *HiddifyInstance) connectionInfo(_ ConnectionInfo) ConnectionInfo {
	var info ConnectionInfo
	box, ctx := h.running()
	history := h.UrlTestHistory()
	if ctx == nil || box == nil || history == nil {
		return info
	}
	picked := h.memberInUse(box, config.OutboundSelectTag)
	if picked == "" {
		return info
	}
	server := picked
	if isGroupTag(box, picked) {
		info.Group = TrimTagName(picked)
		if member := h.memberInUse(box, picked); member != "" {
			server = member
		}
	}
	info.Proxy = TrimTagName(server)
	if outbound, ok := box.Outbound().Outbound(server); ok {
		info.Type = libbox.ProxyDisplayType(outbound.Type())
	}
	info.Delay = historyDelay(history.LoadURLTestHistory(server))
	return info
}

func (h *HiddifyInstance) memberInUse(box *sbox.Box, tag string) string {
	outbound, ok := box.Outbound().Outbound(tag)
	if !ok {
		return ""
	}
	group, isGroup := outbound.(adapter.OutboundGroup)
	if !isGroup {
		return tag
	}
	return groupNow(group)
}
