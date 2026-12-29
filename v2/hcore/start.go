package hcore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/hiddify/hiddify-core/v2/db"
	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
	"github.com/sagernet/sing-box/option"
)

func (s *CoreService) Start(ctx context.Context, in *StartRequest) (*CoreInfoResponse, error) {
	return startInBackground(in), nil
}

func (s *CoreService) StartService(ctx context.Context, in *StartRequest) (*CoreInfoResponse, error) {
	return startInBackground(in), nil
}

func startInBackground(in *StartRequest) *CoreInfoResponse {
	queue.Lock()
	defer queue.Unlock()
	if startingLocked() {
		return &CoreInfoResponse{
			CoreState:   currentCoreState(),
			MessageType: MessageType_ALREADY_STARTED,
			Message:     "instance already started",
		}
	}
	if queue.pending > 0 || currentCoreState() != CoreStates_STOPPED {
		return &CoreInfoResponse{
			CoreState:   currentCoreState(),
			MessageType: MessageType_INSTANCE_NOT_STOPPED,
			Message:     "the core can be started only once it is stopped",
		}
	}
	queueStartLocked(BaseContext(nil), in)
	return &CoreInfoResponse{CoreState: CoreStates_STARTING, MessageType: MessageType_EMPTY}
}

func Start(ctx context.Context, in *StartRequest) (*CoreInfoResponse, error) {
	return StartService(ctx, in)
}

func StartService(ctx context.Context, in *StartRequest) (*CoreInfoResponse, error) {
	queue.Lock()
	result := queueStartLocked(ctx, in)
	queue.Unlock()
	return wait(result)
}

func queueStartLocked(ctx context.Context, in *StartRequest) <-chan operationResult {
	ctx = withStopSignalLocked(ctx)
	hopt := static.settings()
	return enqueueLocked(operationStart, "start", func() (*CoreInfoResponse, error) {
		if err := contextErr(ctx); err != nil {
			return cancelledStart(err)
		}
		return startServiceLocked(ctx, in, hopt)
	})
}

func cancelledStart(err error) (*CoreInfoResponse, error) {
	Log(LogLevel_WARNING, LogType_CORE, "start cancelled: ", err.Error())
	if errors.Is(err, errStopped) {
		stateMu.Lock()
		if currentCoreState() == CoreStates_STARTING {
			setCoreState(CoreStates_STOPPED)
		}
		stateMu.Unlock()
		return &CoreInfoResponse{CoreState: CoreStates_STOPPED, MessageType: MessageType_INSTANCE_NOT_STARTED, Message: "start cancelled"}, err
	}
	return SetCoreStatus(CoreStates_STOPPED, MessageType_INSTANCE_NOT_STARTED, "start cancelled"), err
}

var currentProfileName atomic.Value

func CurrentProfileName() string {
	if v, ok := currentProfileName.Load().(string); ok {
		return v
	}
	return ""
}

func saveLastStartRequest(in *StartRequest) error {
	if in.ConfigContent == "" && in.ConfigPath == "" {
		return nil
	}
	currentProfileName.Store(in.ConfigName)
	settings := db.GetTable[hcommon.AppSettings]()
	return settings.UpdateInsert(
		&hcommon.AppSettings{
			Id:    "lastStartRequestPath",
			Value: workingRelative(in.ConfigPath),
		},
		&hcommon.AppSettings{
			Id:    "lastStartRequestContent",
			Value: in.ConfigContent,
		},
		&hcommon.AppSettings{
			Id:    "lastStartRequestName",
			Value: in.ConfigName,
		},
		&hcommon.AppSettings{
			Id:    "lastStartRequestDisableMemoryLimit",
			Value: in.DisableMemoryLimit,
		},
	)
}

func workingRelative(path string) string {
	if sWorkingPath == "" || !filepath.IsAbs(path) {
		return path
	}
	if relative, err := filepath.Rel(sWorkingPath, path); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return relative
	}
	return path
}

func inWorkingDir(path string) string {
	if path == "" || sWorkingPath == "" {
		return path
	}
	if !filepath.IsAbs(path) {
		return filepath.Join(sWorkingPath, path)
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	marker := string(filepath.Separator) + filepath.Base(sWorkingPath) + string(filepath.Separator)
	if index := strings.LastIndex(path, marker); index >= 0 {
		moved := filepath.Join(sWorkingPath, path[index+len(marker):])
		if _, err := os.Stat(moved); err == nil {
			return moved
		}
	}
	return path
}

func loadLastStartRequestIfNeeded(in *StartRequest) (*StartRequest, error) {
	if in != nil && (in.ConfigContent != "" || in.ConfigPath != "") {
		return in, nil
	}
	settings := db.GetTable[hcommon.AppSettings]()
	lastPath, err := settings.Get("lastStartRequestPath")
	if err != nil {
		return nil, err
	}
	lastContent, err := settings.Get("lastStartRequestContent")
	if err != nil {
		return nil, err
	}
	lastName, err := settings.Get("lastStartRequestName")
	if err != nil {
		return nil, err
	}
	request := &StartRequest{
		ConfigPath:    inWorkingDir(lastPath.Value.(string)),
		ConfigContent: lastContent.Value.(string),
		ConfigName:    lastName.Value.(string),
	}
	if disable, err := settings.Get("lastStartRequestDisableMemoryLimit"); err == nil {
		request.DisableMemoryLimit, _ = disable.Value.(bool)
	}
	return request, nil
}

func buildConfigForRun(ctx context.Context, in *StartRequest, hopt *config.HiddifyOptions) (*option.Options, *config.SystemProxyTarget, error) {
	options, err := buildConfigWith(ctx, in, hopt)
	if err != nil {
		return nil, nil, err
	}
	delegated := takeDelegatedSystemProxy(options, hopt)
	return options, delegated, nil
}

func saveCurrentConfig(ctx context.Context, path string, options option.Options) {
	if sWorkingPath == "" {
		return
	}
	if err := config.SaveCurrentConfig(ctx, path, options); err != nil {
		Log(LogLevel_WARNING, LogType_CORE, "save current config: ", err.Error())
	}
}

func startServiceLocked(ctx context.Context, in *StartRequest, hopt *config.HiddifyOptions) (coreResponse *CoreInfoResponse, err error) {
	if currentCoreState() != CoreStates_STOPPED {
		return &CoreInfoResponse{
			CoreState:   currentCoreState(),
			MessageType: MessageType_ALREADY_STARTED,
			Message:     "instance already started",
		}, nil
	}
	watch := newStopwatch("start")
	SetCoreStatus(CoreStates_STARTING, MessageType_EMPTY, "")

	in, err = loadLastStartRequestIfNeeded(in)
	if err != nil {
		return errorWrapper(MessageType_ERROR_BUILDING_CONFIG, err)
	}
	static.previousStartRequest = in

	if hopt == nil {
		return errorWrapper(
			MessageType_ERROR_BUILDING_CONFIG,
			errors.New("HiddifyOptions not initialized"),
		)
	}

	watch.step("loading the request")
	options, delegatedProxy, err := buildConfigForRun(ctx, in, hopt)
	if err != nil {
		return errorWrapper(MessageType_ERROR_BUILDING_CONFIG, err)
	}
	watch.step("building the config")
	if err := contextErr(ctx); err != nil {
		return cancelledStart(err)
	}
	saveLastStartRequest(in)

	currentBuildConfigPath := filepath.Join(sWorkingPath, "data/current-config.json")
	saveCurrentConfig(ctx, currentBuildConfigPath, *options)
	if static.debug.Load() {
		if pout, mErr := options.MarshalJSONContext(ctx); mErr == nil {
			Log(LogLevel_INFO, LogType_CORE, "Current Config is:\n", string(pout))
		}
	}
	watch.step("saving the config")
	if in.DelayStart {
		sleepContext(ctx, 1000*time.Millisecond)
	}
	if err := contextErr(ctx); err != nil {
		return cancelledStart(err)
	}
	startMemoryLog()
	engineApplying(options)
	interrupt, releaseInterrupt := startInterrupt(ctx)
	defer releaseInterrupt()
	rs, err := newRunningService(ctx, *options, static.globalPlatformInterface, interrupt)
	watch.step("starting the service")
	if err != nil && contextErr(ctx) == nil && config.AutoRedirectFailed(options, err) {
		Log(LogLevel_WARNING, LogType_CORE, "auto-redirect is not available here, starting the TUN without it: ", err.Error())
		config.DropAutoRedirect(options)
		saveCurrentConfig(ctx, currentBuildConfigPath, *options)
		engineApplying(options)
		rs, err = newRunningService(ctx, *options, static.globalPlatformInterface, interrupt)
		watch.step("starting the service without auto-redirect")
	}
	if errors.Is(err, errStartAbandoned) {
		watch.done("left behind: " + err.Error())
		reason := contextErr(ctx)
		if reason == nil {
			reason = errStopped
		}
		return cancelledStart(fmt.Errorf("%w: %w", reason, err))
	}
	if reason := contextErr(ctx); reason != nil {
		if rs != nil {
			if closeErr := closeRunningService(rs); closeErr != nil {
				Log(LogLevel_ERROR, LogType_CORE, "closing cancelled service: ", closeErr.Error())
			} else {
				engineClosed()
			}
		} else {
			engineClosed()
		}
		return cancelledStart(reason)
	}
	if err != nil {
		engineClosed()
		watch.done("failed: " + err.Error())
		return errorWrapper(MessageType_START_SERVICE, err)
	}
	static.commandServer.Store(rs.commandServer)
	static.startedService.Store(rs.started)
	beat()
	engineApplied(true)
	recordDelegatedSystemProxy(delegatedProxy)
	if static.debug.Load() {
		dumpGoroutinesToFile(fmt.Sprint(sWorkingPath, "/data/goroutine-start.log"))
	}
	for _, inb := range options.Inbounds {
		if opts, ok := inb.Options.(*option.SocksInboundOptions); ok && opts != nil {
			static.ListenPort = opts.ListenPort
		} else if opts, ok := inb.Options.(*option.HTTPMixedInboundOptions); ok && opts != nil {
			static.ListenPort = opts.ListenPort
		}
	}
	// Mark STARTED right away once sing-box is up; background URLTest updates latency dynamically.
	response, ok := setCoreStatusIf([]CoreStates{CoreStates_STARTING}, CoreStates_STARTED, MessageType_EMPTY, "")
	if !ok {
		return &CoreInfoResponse{CoreState: currentCoreState(), MessageType: MessageType_INSTANCE_NOT_STARTED, Message: "start cancelled"}, errStopped
	}
	startConnectivityWatcher()
	static.triggerInitialURLTest()
	watch.done("core is up (STARTED)")
	return response, nil
}
