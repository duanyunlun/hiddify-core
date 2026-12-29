package hcore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/sagernet/sing-box/experimental/libbox"
)

func (s *CoreService) HotReload(ctx context.Context, in *StartRequest) (*CoreInfoResponse, error) {
	return HotReload(BaseContext(nil), in)
}

func HotReload(ctx context.Context, in *StartRequest) (*CoreInfoResponse, error) {
	queue.Lock()
	ctx = withStopSignalLocked(ctx)
	hopt := static.settings()
	result := enqueueLocked(operationStart, "hotreload", func() (coreResponse *CoreInfoResponse, err error) {
		defer config.DeferPanicToError("hotreload", func(recoveredErr error) {
			coreResponse, err = hotReloadPanicked(recoveredErr)
		})
		return hotReloadLocked(ctx, in, hopt)
	})
	queue.Unlock()
	return wait(result)
}

func hotReloadPanicked(err error) (*CoreInfoResponse, error) {
	if currentCoreState() == CoreStates_STARTING {
		return errorWrapper(MessageType_UNEXPECTED_ERROR, err)
	}
	setCoreStatusIf([]CoreStates{CoreStates_HOT_RELOADING}, CoreStates_STARTED, MessageType_EMPTY, "")
	return hotReloadError(MessageType_UNEXPECTED_ERROR, err)
}

func hotReloadLocked(ctx context.Context, in *StartRequest, hopt *config.HiddifyOptions) (*CoreInfoResponse, error) {
	if err := contextErr(ctx); err != nil {
		return hotReloadError(MessageType_HOT_RELOAD_FAILED, fmt.Errorf("hot reload cancelled: %w", err))
	}
	switch currentCoreState() {
	case CoreStates_STOPPED:
		return startServiceLocked(ctx, in, hopt)
	case CoreStates_WAITING, CoreStates_STARTED, CoreStates_NO_AVAILABLE_PROXIES, CoreStates_HOT_RELOADING:
		response, err := hotReloadService(ctx, in, hopt)
		if err != nil {
			setCoreStatusIf([]CoreStates{CoreStates_HOT_RELOADING}, CoreStates_STARTED, MessageType_EMPTY, "")
			return response, err
		}
		if response, ok := setCoreStatusIf([]CoreStates{CoreStates_HOT_RELOADING}, CoreStates_STARTED, MessageType_EMPTY, ""); ok {
			startConnectivityWatcher()
			static.triggerInitialURLTest()
			notifyPingUpdate(true)
			return response, nil
		}
		return &CoreInfoResponse{CoreState: currentCoreState(), MessageType: MessageType_EMPTY}, nil
	default:
		return hotReloadError(MessageType_HOT_RELOAD_FAILED, fmt.Errorf("core is %s", currentCoreState()))
	}
}

func hotReloadService(ctx context.Context, in *StartRequest, hopt *config.HiddifyOptions) (*CoreInfoResponse, error) {
	in, err := loadLastStartRequestIfNeeded(in)
	if err != nil {
		return hotReloadError(MessageType_ERROR_BUILDING_CONFIG, err)
	}
	if hopt == nil {
		return hotReloadError(MessageType_ERROR_BUILDING_CONFIG, errors.New("HiddifyOptions not initialized"))
	}
	cs := static.commandServer.Load()
	ss := static.startedService.Load()
	if cs == nil && ss == nil {
		return hotReloadError(MessageType_HOT_RELOAD_FAILED, errors.New("no running service to hot reload"))
	}
	options, delegatedProxy, err := buildConfigForRun(ctx, in, hopt)
	if err != nil {
		return hotReloadError(MessageType_ERROR_BUILDING_CONFIG, err)
	}
	if err := config.CheckConfigOptions(ctx, options); err != nil {
		return hotReloadError(MessageType_ERROR_BUILDING_CONFIG, err)
	}
	if err := contextErr(ctx); err != nil {
		return hotReloadError(MessageType_HOT_RELOAD_FAILED, fmt.Errorf("hot reload cancelled: %w", err))
	}
	content, err := options.MarshalJSONContext(ctx)
	if err != nil {
		return hotReloadError(MessageType_ERROR_BUILDING_CONFIG, err)
	}
	configStr := unsafe.String(unsafe.SliceData(content), len(content))

	setCoreStatusIf(running, CoreStates_HOT_RELOADING, MessageType_EMPTY, "")
	engineApplying(options)
	if cs != nil {
		err = cs.StartOrReloadService(configStr, &libbox.OverrideOptions{})
	} else {
		err = ss.StartOrReloadService(ctx, configStr, nil)
	}
	engineApplied(err == nil)
	if err != nil {
		return hotReloadError(MessageType_HOT_RELOAD_FAILED, err)
	}
	recordDelegatedSystemProxy(delegatedProxy)
	static.previousStartRequest = in
	saveLastStartRequest(in)
	saveCurrentConfig(ctx, filepath.Join(sWorkingPath, "data/current-config.json"), *options)
	Log(LogLevel_INFO, LogType_CORE, "hot reload: succeeded")
	return &CoreInfoResponse{CoreState: CoreStates_STARTED, MessageType: MessageType_EMPTY}, nil
}

func hotReloadError(messageType MessageType, err error) (*CoreInfoResponse, error) {
	err = redactError(err)
	Log(LogLevel_ERROR, LogType_CORE, "hot reload: ", err.Error())
	state := currentCoreState()
	if state == CoreStates_HOT_RELOADING {
		state = CoreStates_STARTED
	}
	return &CoreInfoResponse{
		CoreState:   state,
		MessageType: messageType,
		Message:     err.Error(),
	}, err
}
