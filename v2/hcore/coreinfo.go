package hcore

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
	"google.golang.org/grpc"
)

var stateMu sync.Mutex

var lastCoreInfo atomic.Pointer[CoreInfoResponse]

func SetCoreStatus(state CoreStates, msgType MessageType, message string) *CoreInfoResponse {
	stateMu.Lock()
	defer stateMu.Unlock()
	return setCoreStatusLocked(state, msgType, message)
}

func setCoreStatusIf(from []CoreStates, state CoreStates, msgType MessageType, message string) (*CoreInfoResponse, bool) {
	stateMu.Lock()
	defer stateMu.Unlock()
	if !slices.Contains(from, currentCoreState()) {
		return nil, false
	}
	if last := currentCoreInfo(); last.CoreState == state && last.MessageType == msgType && last.Message == message {
		return nil, false
	}
	return setCoreStatusLocked(state, msgType, message), true
}

func setCoreStatusLocked(state CoreStates, msgType MessageType, message string) *CoreInfoResponse {
	message = redactString(message)
	msg := fmt.Sprintf("%s: %s %s", state.String(), msgType.String(), message)
	if msgType == MessageType_EMPTY {
		msg = fmt.Sprintf("%s: %s", state.String(), message)
	}
	Log(LogLevel_INFO, LogType_CORE, msg)
	setCoreState(state)
	info := CoreInfoResponse{
		CoreState:   state,
		MessageType: msgType,
		Message:     message,
	}
	lastCoreInfo.Store(&info)
	static.coreInfoObserver.Publish(&info)

	return &info
}

func currentCoreInfo() *CoreInfoResponse {
	state := currentCoreState()
	if last := lastCoreInfo.Load(); last != nil && last.CoreState == state {
		return last
	}
	return &CoreInfoResponse{CoreState: state, MessageType: MessageType_EMPTY}
}

func setCoreState(state CoreStates) {
	static.CoreState = state
	coreState.Store(int32(state))
}

func (s *CoreService) CoreInfoListener(req *hcommon.Empty, stream grpc.ServerStreamingServer[CoreInfoResponse]) error {
	coreSub := static.coreInfoObserver.Subscribe(32)
	defer static.coreInfoObserver.Unsubscribe(coreSub)
	stream.Send(currentCoreInfo())
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case info, ok := <-coreSub:
			if !ok {
				return nil
			}
			stream.Send(info)
		}
	}
}
