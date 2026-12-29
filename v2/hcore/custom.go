package hcore

import (
	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/sagernet/sing-box/log"
)

func errorWrapper(state MessageType, err error) (*CoreInfoResponse, error) {
	err = redactError(err)
	Log(LogLevel_FATAL, LogType_CORE, err.Error())
	return StopAndAlert(state, err.Error()), err
}

func StopAndAlert(msgType MessageType, message string) *CoreInfoResponse {
	stopConnectivityWatcher()
	cs := static.commandServer.Swap(nil)
	ss := static.startedService.Swap(nil)
	heartbeatStopped()
	if cs != nil {
		if err := cs.CloseService(); err == nil {
			engineClosed()
		}
		cs.Close()
	} else if ss != nil {
		if err := closeService(ss); err == nil {
			engineClosed()
		}
	}
	response := SetCoreStatus(CoreStates_STOPPED, msgType, message)
	tellCoreStopped(msgType, message)
	return response
}

func Close(mode SetupMode) (err error) {
	defer config.DeferPanicToError("close", func(recovered error) {
		Log(LogLevel_FATAL, LogType_CORE, recovered.Error())
		err = recovered
	})
	log.Debug("[Service] Closing")

	_, err = Stop()
	if oomErr := closeOOMRecorder(); oomErr != nil {
		Log(LogLevel_WARNING, LogType_CORE, "removing the OOM draft: ", oomErr.Error())
	}
	if proxyErr := DisableUserSystemProxy(); proxyErr != nil {
		Log(LogLevel_WARNING, LogType_CORE, "restoring the system proxy: ", proxyErr.Error())
	}
	CloseGrpcServer(mode)

	return err
}
