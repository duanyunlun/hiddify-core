package hcore

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strings"
	"time"

	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/hiddify/hiddify-core/v2/db"
	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/protocol/group"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/memory"
	"github.com/wlynxg/anet"
	"google.golang.org/grpc"
)

func trafficSince(previous, current int64) int64 {
	if current < previous {
		return current
	}
	return current - previous
}

func (h *HiddifyInstance) readStatus(prev *SystemInfo) *SystemInfo {
	var message SystemInfo
	message.Memory = int64(memory.Inuse())
	message.Goroutines = int32(runtime.NumGoroutine())

	if ins := h.Instance(); ins != nil {
		if tm := ins.TrafficManager(); tm != nil {
			up, down := tm.Total()
			message.UplinkTotal = up
			message.DownlinkTotal = down
			conns := int32(tm.ConnectionsLen())
			message.ConnectionsIn = conns
			message.ConnectionsOut = conns
		}
		if prev != nil {
			message.Uplink = trafficSince(prev.UplinkTotal, message.UplinkTotal)
			message.Downlink = trafficSince(prev.DownlinkTotal, message.DownlinkTotal)
		}
		if box := h.Box(); box != nil {
			current := ""
			if currentOutBound, ok := box.Outbound().Outbound(config.OutboundSelectTag); ok {
				if selectOutBound, ok := currentOutBound.(*group.Selector); ok {
					current = groupNow(selectOutBound)
					message.CurrentOutbound = TrimTagName(current)
				}
			}
			if currentOutBound, ok := box.Outbound().Outbound(current); ok {
				if g, ok := currentOutBound.(adapter.OutboundGroup); ok {
					if now := groupNow(g); now != "" {
						message.CurrentOutbound = fmt.Sprint(message.CurrentOutbound, "→", TrimTagName(now))
					}
				}
			}
		}

		message.CurrentProfile = CurrentProfileName()
		if message.CurrentProfile == "" {
			settings := db.GetTable[hcommon.AppSettings]()
			if lastName, err := settings.Get("lastStartRequestName"); err == nil {
				message.CurrentProfile, _ = lastName.Value.(string)
			}
		}
	}

	return &message
}

func (s *CoreService) GetSystemInfo(ctx context.Context, req *hcommon.Empty) (*SystemInfo, error) {
	return static.readStatus(nil), nil
}

func (s *CoreService) GetSystemInfoStream(req *hcommon.Empty, stream grpc.ServerStreamingServer[SystemInfo]) error {
	return static.GetSystemInfo(stream)
}

func (h *HiddifyInstance) MakeSureContextIsNew(streamContext context.Context) {
	for range 10 {
		if ctx := h.Context(); ctx != nil {
			select {
			case <-ctx.Done():
			default:
				return
			}
		}
		select {
		case <-streamContext.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (h *HiddifyInstance) GetSystemInfo(stream grpc.ServerStreamingServer[SystemInfo]) error {
	h.MakeSureContextIsNew(stream.Context())

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	ctx := h.Context()
	if ctx == nil {
		return E.New("service not ready")
	}
	currentStatus := h.readStatus(nil)
	if err := stream.Send(currentStatus); err != nil {
		Log(LogLevel_ERROR, LogType_CORE, "send System Info failed", err)
	}
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			currentStatus = h.readStatus(currentStatus)
			if err := stream.Send(currentStatus); err != nil {
				return err
			}
		}
	}
}

func (s *CoreService) SelectOutbound(ctx context.Context, in *SelectOutboundRequest) (*hcommon.Response, error) {
	return static.SelectOutbound(in)
}

func (h *HiddifyInstance) SelectOutbound(in *SelectOutboundRequest) (*hcommon.Response, error) {
	Log(LogLevel_DEBUG, LogType_CORE, "select outbound: ", in.GroupTag, " -> ", in.OutboundTag)
	box := h.Box()
	if box == nil {
		err := E.New("service not started")
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	outboundGroup, isLoaded := box.Outbound().Outbound(in.GroupTag)
	if !isLoaded {
		err := E.New("selector not found: ", in.GroupTag)
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	selector, isSelector := outboundGroup.(*group.Selector)
	if !isSelector {
		err := E.New("outbound is not a selector: ", in.GroupTag)
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	if !selector.SelectOutbound(in.OutboundTag) {
		err := E.New("outbound not found in selector: ", in.GroupTag)
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	notifyPingUpdate(true)
	return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
}

func (s *CoreService) UrlTest(ctx context.Context, in *UrlTestRequest) (*hcommon.Response, error) {
	return static.UrlTest(in)
}

func (s *CoreService) UrlTestActive(ctx context.Context, in *hcommon.Empty) (*hcommon.Response, error) {
	return static.UrlTestActive()
}

func (h *HiddifyInstance) UrlTestActive() (*hcommon.Response, error) {
	box := h.Box()
	if box == nil {
		return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
	}
	outboundGroup, isLoaded := box.Outbound().Outbound(config.OutboundSelectTag)
	if !isLoaded {
		err := E.New("selector not found: ", config.OutboundSelectTag)
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	selector, isSelector := outboundGroup.(adapter.OutboundGroup)
	if !isSelector {
		err := E.New("outbound is not a selector: ", config.OutboundSelectTag)
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	now := groupNow(selector)
	if now == "" {
		err := E.New("outbound not found in selector: ", config.OutboundSelectTag)
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	now = resolveActiveOutbound(box, now)
	return h.UrlTest(&UrlTestRequest{Tag: now})
}

func (h *HiddifyInstance) UrlTest(in *UrlTestRequest) (*hcommon.Response, error) {
	if _, ctx := h.running(); ctx == nil {
		return nil, E.New("service not ready")
	}
	if len(in.Tags) > 0 {
		h.testTagsAsync(in.Tags)
		return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
	}
	if in.Tag == "" {
		return h.UrlTestActive()
	}
	h.testTagsAsync([]string{in.Tag})
	return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
}

func (s *CoreService) GetLANIP(ctx context.Context, req *hcommon.Empty) (*LANIPResponse, error) {
	ifaces, err := anet.Interfaces()
	if err != nil {
		Log(LogLevel_ERROR, LogType_CORE, "GetLANIP failed: ", err)
		return &LANIPResponse{Ip: "127.0.0.1"}, nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.Contains(name, "tun") || strings.Contains(name, "tap") ||
			strings.Contains(name, "wintun") || strings.Contains(name, "utun") ||
			strings.Contains(name, "vpn") || strings.Contains(name, "ppp") {
			continue
		}
		addrs, err := anet.InterfaceAddrsByInterface(&iface)
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			if ip4[0] == 10 ||
				(ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) ||
				(ip4[0] == 192 && ip4[1] == 168) {
				return &LANIPResponse{Ip: ip4.String()}, nil
			}
		}
	}
	return &LANIPResponse{Ip: "127.0.0.1"}, nil
}
