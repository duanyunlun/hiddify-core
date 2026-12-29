package hcore

import (
	"context"
	"fmt"

	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
)

var stoppable = append([]CoreStates{CoreStates_STARTING, CoreStates_HOT_RELOADING}, running...)

func (s *CoreService) Stop(ctx context.Context, empty *hcommon.Empty) (*CoreInfoResponse, error) {
	queue.Lock()
	defer queue.Unlock()
	if !startingLocked() {
		return &CoreInfoResponse{CoreState: currentCoreState(), MessageType: MessageType_ALREADY_STOPPED}, nil
	}
	queueStopLocked()
	setCoreStatusIf(stoppable, CoreStates_STOPPING, MessageType_EMPTY, "")
	return &CoreInfoResponse{CoreState: CoreStates_STOPPING, MessageType: MessageType_EMPTY}, nil
}

func Stop() (*CoreInfoResponse, error) {
	queue.Lock()
	result := queueStopLocked()
	setCoreStatusIf(stoppable, CoreStates_STOPPING, MessageType_EMPTY, "")
	queue.Unlock()
	return wait(result)
}

func queueStopLocked() <-chan operationResult {
	signalStopLocked()
	return enqueueLocked(operationStop, "stop", stopLocked)
}

func stopLocked() (*CoreInfoResponse, error) {
	watch := newStopwatch("stop")
	stopConnectivityWatcher()
	watch.step("ending the connectivity watcher")
	setCoreStatusIf(stoppable, CoreStates_STOPPING, MessageType_EMPTY, "")
	cs := static.commandServer.Swap(nil)
	ss := static.startedService.Swap(nil)
	if cs == nil && ss == nil {
		return SetCoreStatus(CoreStates_STOPPED, MessageType_ALREADY_STOPPED, ""), nil
	}
	heartbeatStopped()

	var err error
	if cs != nil {
		err = cs.CloseService()
		cs.Close()
	} else {
		err = closeService(ss)
	}
	watch.step("closing the service")
	if err != nil {
		Log(LogLevel_WARNING, LogType_CORE, "closing the service: ", err.Error())
		dumpGoroutinesToFile(fmt.Sprint(sWorkingPath, "/data/goroutine-stop.log"))
	} else {
		engineClosed()
	}
	watch.done("core is stopped")

	return SetCoreStatus(CoreStates_STOPPED, MessageType_EMPTY, ""), nil
}
