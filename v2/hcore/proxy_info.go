package hcore

import (
	"strings"
	"time"

	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
	sbox "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/experimental/libbox"
	G "github.com/sagernet/sing-box/protocol/group"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
)

func groupNow(group adapter.OutboundGroup) string {
	if selected := group.Selected(N.NetworkTCP); selected != nil {
		return selected.Tag()
	}
	return ""
}

func resolveActiveOutbound(box *sbox.Box, tag string) string {
	for range 8 {
		outbound, loaded := box.Outbound().Outbound(tag)
		if !loaded {
			return tag
		}
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			return tag
		}
		next := groupNow(group)
		if next == "" || next == tag {
			return tag
		}
		tag = next
	}
	return tag
}

func (h *HiddifyInstance) GetProxyInfo(history *urltest.HistoryStorage, detour adapter.Outbound) *OutboundInfo {
	out := &OutboundInfo{}
	out.Tag = detour.Tag()
	out.Type = libbox.ProxyDisplayType(detour.Type())
	out.TagDisplay = TrimTagName(out.Tag)
	out.IsSecure = true

	if group, isGroup := detour.(adapter.OutboundGroup); isGroup {
		out.IsGroup = true
		gnow := groupNow(group)
		out.GroupSelectedTag = &gnow
		if gnow != "" {
			dtag := TrimTagName(gnow)
			out.GroupSelectedTagDisplay = &dtag
		}
	}

	var testHistory *adapter.URLTestHistory
	if history != nil {
		if out.IsGroup {
			if box := h.Box(); box != nil {
				resolved := resolveActiveOutbound(box, out.Tag)
				testHistory = history.LoadURLTestHistory(resolved)
			}
		} else {
			testHistory = history.LoadURLTestHistory(out.Tag)
		}
	}
	if testHistory != nil {
		out.UrlTestTime = timestamppb.New(testHistory.Time)
		out.UrlTestDelay = int32(testHistory.Delay)
		out.SortDelay = out.UrlTestDelay
	}
	if deps := detour.Dependencies(); len(deps) == 1 {
		out.Detour = deps[0]
	}
	return out
}

func (h *HiddifyInstance) GetAllProxiesInfo(onlyMain bool) *OutboundGroupList {
	box, ctx := h.running()
	if ctx == nil || box == nil {
		return nil
	}
	history := h.UrlTestHistory()
	cacheFile := service.FromContext[adapter.CacheFile](ctx)

	converted := make(map[string]*OutboundInfo)
	infoOf := func(tag string) *OutboundInfo {
		if info, done := converted[tag]; done {
			return info
		}
		var info *OutboundInfo
		if it, loaded := box.Outbound().Outbound(tag); loaded {
			info = h.GetProxyInfo(history, it)
		}
		converted[tag] = info
		return info
	}

	var groups OutboundGroupList
	for _, it := range box.Outbound().Outbounds() {
		iGroup, isGroup := it.(adapter.OutboundGroup)
		if !isGroup {
			continue
		}
		var group OutboundGroup
		group.Tag = iGroup.Tag()
		group.Type = iGroup.Type()
		_, group.Selectable = iGroup.(*G.Selector)
		selectedTag := groupNow(iGroup)
		group.Selected = selectedTag
		if cacheFile != nil {
			if isExpand, loaded := cacheFile.LoadGroupExpand(group.Tag); loaded {
				group.IsExpand = isExpand
			}
		}
		for _, itemTag := range iGroup.All() {
			if onlyMain && itemTag != selectedTag {
				continue
			}
			pinfo := infoOf(itemTag)
			if pinfo == nil {
				continue
			}
			pinfo.IsSelected = itemTag == selectedTag
			pinfo.IsVisible = !strings.Contains(itemTag, "§hide§")
			group.Items = append(group.Items, pinfo)
		}
		if len(group.Items) == 0 {
			continue
		}
		groups.Items = append(groups.Items, &group)
	}
	return &groups
}

func TrimTagName(tag string) string {
	return strings.Trim(strings.Split(tag, "§")[0], " ")
}

func (s *CoreService) OutboundsInfo(req *hcommon.Empty, stream grpc.ServerStreamingServer[OutboundGroupList]) error {
	return static.AllProxiesInfoStream(stream, false)
}

func (s *CoreService) MainOutboundsInfo(req *hcommon.Empty, stream grpc.ServerStreamingServer[OutboundGroupList]) error {
	return static.AllProxiesInfoStream(stream, true)
}

func (h *HiddifyInstance) AllProxiesInfoStream(stream grpc.ServerStreamingServer[OutboundGroupList], onlyMain bool) error {
	h.MakeSureContextIsNew(stream.Context())

	ctx := h.Context()
	if ctx == nil {
		return E.New("hiddify service not found")
	}

	var sent *OutboundGroupList
	send := func() error {
		info := h.GetAllProxiesInfo(onlyMain)
		if info == nil {
			return nil
		}
		if onlyMain && sent != nil && proto.Equal(sent, info) {
			return nil
		}
		sent = info
		return stream.Send(info)
	}
	if err := send(); err != nil {
		return err
	}

	changes := pingObserver.Subscribe(32)
	defer pingObserver.Unsubscribe(changes)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	const debounceWindow = 400 * time.Millisecond
	var (
		timer   *time.Timer
		timerCh <-chan time.Time
	)
	stopTimer := func() {
		if timer == nil {
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer = nil
		timerCh = nil
	}
	defer stopTimer()

	for {
		select {
		case <-stream.Context().Done():
			return nil
		case <-ctx.Done():
			return nil
		case ev, ok := <-changes:
			if !ok {
				return nil
			}
			if ev.priority {
				stopTimer()
				if err := send(); err != nil {
					return err
				}
				continue
			}
			if timer == nil {
				timer = time.NewTimer(debounceWindow)
				timerCh = timer.C
			}
		case <-timerCh:
			stopTimer()
			if err := send(); err != nil {
				return err
			}
		case <-ticker.C:
			if err := send(); err != nil {
				return err
			}
		}
	}
}
