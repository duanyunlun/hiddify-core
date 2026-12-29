package hcore

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/uuid/v5"
	"github.com/hiddify/hiddify-core/v2/hcommon"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	connectionsInterval    = time.Second
	connectionsMinInterval = 500 * time.Millisecond
)

func (s *CoreService) ConnectionsListener(req *ConnectionsRequest, stream grpc.ServerStreamingServer[ConnectionList]) error {
	return static.ConnectionsListener(req, stream)
}

func (s *CoreService) CloseConnection(ctx context.Context, req *CloseConnectionRequest) (*hcommon.Response, error) {
	return static.CloseConnection(req)
}

var errNoConnectionList = status.Error(codes.FailedPrecondition, "connection tracker not ready")

func (h *HiddifyInstance) ConnectionsListener(req *ConnectionsRequest, stream grpc.ServerStreamingServer[ConnectionList]) error {
	h.MakeSureContextIsNew(stream.Context())
	ctx := h.Context()
	if ctx == nil {
		return status.Error(codes.Unavailable, "service not ready")
	}
	manager := h.TrafficManager()
	if manager == nil {
		return errNoConnectionList
	}
	interval := connectionsInterval
	if req.GetIntervalMs() > 0 {
		interval = max(time.Duration(req.GetIntervalMs())*time.Millisecond, connectionsMinInterval)
	}
	findProcess := false
	if options := static.HiddifyOptions.Load(); options != nil {
		findProcess = options.FindProcess
	}
	list := connectionLister{previous: map[uuid.UUID][2]int64{}}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		message := list.next(manager, time.Now())
		message.FindProcess = findProcess
		if err := stream.Send(message); err != nil {
			return err
		}
		select {
		case <-stream.Context().Done():
			return nil
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

type connectionLister struct {
	previous map[uuid.UUID][2]int64
	at       time.Time
}

func (l *connectionLister) next(manager *trafficcontrol.Manager, now time.Time) *ConnectionList {
	trackers := manager.Connections()
	elapsed := now.Sub(l.at).Seconds()
	current := make(map[uuid.UUID][2]int64, len(trackers))
	connections := make([]*Connection, 0, len(trackers))
	for _, tracker := range trackers {
		if tracker.OutboundType == C.TypeDNS {
			continue
		}
		connection := connectionOf(tracker)
		current[tracker.ID] = [2]int64{connection.Upload, connection.Download}
		if before, seen := l.previous[tracker.ID]; seen && elapsed > 0 {
			connection.UploadSpeed = int64(float64(max(connection.Upload-before[0], 0)) / elapsed)
			connection.DownloadSpeed = int64(float64(max(connection.Download-before[1], 0)) / elapsed)
		}
		connections = append(connections, connection)
	}
	slices.SortStableFunc(connections, func(a, b *Connection) int {
		return cmp.Or(cmp.Compare(b.StartedAt, a.StartedAt), strings.Compare(a.Id, b.Id))
	})
	l.previous = current
	l.at = now
	upload, download := manager.Total()
	return &ConnectionList{Connections: connections, UploadTotal: upload, DownloadTotal: download}
}

func connectionOf(tracker *trafficcontrol.TrackerMetadata) *Connection {
	metadata := &tracker.Metadata
	connection := &Connection{
		Id:          tracker.ID.String(),
		Network:     metadata.Network,
		Inbound:     metadata.Inbound,
		InboundType: metadata.InboundType,
		Protocol:    metadata.Protocol,
		Upload:      tracker.Upload.Load(),
		Download:    tracker.Download.Load(),
		StartedAt:   tracker.CreatedAt.UnixMilli(),
	}
	if metadata.Source.IsValid() {
		connection.Source = metadata.Source.String()
	}
	if metadata.Destination.IsValid() {
		connection.Destination = metadata.Destination.String()
	}
	if metadata.Domain != "" {
		connection.Host = metadata.Domain
	} else {
		connection.Host = metadata.Destination.Fqdn
	}
	if process := metadata.ProcessInfo; process != nil {
		if process.ProcessPath != "" {
			connection.Process = process.ProcessPath
		} else if len(process.AndroidPackageNames) > 0 {
			connection.Process = process.AndroidPackageNames[0]
		}
	}
	if tracker.Rule != nil {
		connection.Rule = F.ToString(tracker.Rule, " => ", tracker.Rule.Action())
	}
	connection.Chain = make([]string, 0, len(tracker.Chain))
	for i := len(tracker.Chain) - 1; i >= 0; i-- {
		connection.Chain = append(connection.Chain, tracker.Chain[i])
	}
	return connection
}

func (h *HiddifyInstance) CloseConnection(req *CloseConnectionRequest) (*hcommon.Response, error) {
	failed := func(err error) (*hcommon.Response, error) {
		return &hcommon.Response{Code: hcommon.ResponseCode_FAILED, Message: err.Error()}, err
	}
	if h.Context() == nil {
		return failed(E.New("service not started"))
	}
	manager := h.TrafficManager()
	if manager == nil {
		return failed(errNoConnectionList)
	}
	if req.GetAll() {
		manager.CloseAllConnections()
		return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
	}
	id, err := uuid.FromString(req.GetId())
	if err != nil {
		return failed(status.Error(codes.InvalidArgument, "bad connection id"))
	}
	connection := manager.Connection(id)
	if connection == nil {
		return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
	}
	if err := connection.Close(); err != nil {
		Log(LogLevel_DEBUG, LogType_CORE, "close connection ", id, ": ", err)
	}
	return &hcommon.Response{Code: hcommon.ResponseCode_OK}, nil
}
