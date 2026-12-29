package hcore

import (
	"context"

	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
	C "github.com/sagernet/sing-box/constant"
)

func (s *CoreService) Close(ctx context.Context, closeReq *CloseRequest) (*hcommon.Empty, error) {
	if closeReq == nil {
		return nil, nil
	}
	CloseGrpcServer(closeReq.Mode)
	return &hcommon.Empty{}, nil
}

func Pause() {
	ins := static.Instance()
	if ins == nil || ins.Box() == nil {
		return
	}
	pauseBox(ins.Box(), ins.PauseManager())
}

func Wake() {
	if C.IsIos {
		return
	}
	WakeNow()
	if C.IsDarwin {
		resetNetworkAfterWake()
	}
}

func WakeNow() {
	ins := static.Instance()
	if ins == nil {
		return
	}
	wakeBox(ins.PauseManager())
}

type networkResetter interface {
	ResetNetwork(ctx context.Context)
}

func resetNetworkAfterWake() {
	ins := static.Instance()
	if ins == nil || ins.Box() == nil {
		return
	}
	if network := ins.Box().Network(); network != nil {
		network.ResetNetwork(ins.Context())
	}
}
