package hcore

import (
	"context"
	"encoding/json"
	"os"
	"sync"

	"github.com/hiddify/hiddify-core/v2/config"
	"github.com/hiddify/hiddify-core/v2/db"
	hcommon "github.com/hiddify/hiddify-core/v2/hcommon"
	hutils "github.com/hiddify/hiddify-core/v2/hutils"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

func BuildConfigJson(ctx context.Context, in *StartRequest) (string, error) {
	Log(LogLevel_DEBUG, LogType_CORE, "Building Config JSON")
	hopt := static.settings()
	parsedContent, err := buildConfigWith(ctx, in, hopt)
	if err != nil {
		return "", err
	}
	res, err := parsedContent.MarshalJSONContext(ctx)
	return string(res), err
}

func BuildConfig(ctx context.Context, in *StartRequest) (*option.Options, error) {
	return buildConfigWith(ctx, in, static.settings())
}

func buildConfigWith(ctx context.Context, in *StartRequest, hopt *config.HiddifyOptions) (*option.Options, error) {
	Log(LogLevel_DEBUG, LogType_CORE, "Building Config...")
	readOpt := &config.ReadOptions{Content: in.ConfigContent, Path: in.ConfigPath}
	if !in.EnableRawConfig {
		return config.BuildConfig(ctx, hopt, readOpt)
	}
	options, err := config.ReadSingOptions(ctx, readOpt)
	if err != nil {
		return nil, err
	}
	config.KeepInItsPlace(ctx, options)
	return options, nil
}

func (s *CoreService) Parse(ctx context.Context, in *ParseRequest) (*ParseResponse, error) {
	response, err := Parse(BaseContext(nil), in)
	if err != nil && response != nil {
		return response, nil
	}
	return response, err
}

func Parse(ctx context.Context, in *ParseRequest) (response *ParseResponse, err error) {
	defer config.DeferPanicToError("parse", func(recovered error) {
		Log(LogLevel_ERROR, LogType_CONFIG, recovered.Error())
		response = &ParseResponse{ResponseCode: hcommon.ResponseCode_FAILED, Message: recovered.Error()}
		err = recovered
	})

	path := in.TempPath
	if path == "" {
		path = in.ConfigPath
	}

	hopt := static.settings()
	if hopt == nil {
		hopt = config.DefaultHiddifyOptions()
	}
	data, err := config.ParseConfigBytes(ctx, &config.ReadOptions{
		Path:    path,
		Content: in.Content,
	}, static.debug.Load(), hopt, false)
	if err != nil {
		return &ParseResponse{
			ResponseCode: hcommon.ResponseCode_FAILED,
			Message:      err.Error(),
		}, err
	}
	if in.ConfigPath != "" {
		if err := os.WriteFile(in.ConfigPath, data, 0o644); err != nil {
			return &ParseResponse{
				ResponseCode: hcommon.ResponseCode_FAILED,
				Message:      err.Error(),
			}, err
		}
	}
	return &ParseResponse{
		ResponseCode: hcommon.ResponseCode_OK,
		Content:      string(data),
	}, nil
}

func (s *CoreService) ChangeHiddifySettings(ctx context.Context, in *ChangeHiddifySettingsRequest) (*CoreInfoResponse, error) {
	return ChangeHiddifySettings(in, true)
}

var settingsChange sync.Mutex

func ChangeHiddifySettings(in *ChangeHiddifySettingsRequest, insert bool) (*CoreInfoResponse, error) {
	options := config.DefaultHiddifyOptions()
	if in.HiddifySettingsJson != "" {
		if err := readHiddifySettings(in.HiddifySettingsJson, options); err != nil {
			return nil, err
		}
	}
	settingsChange.Lock()
	defer settingsChange.Unlock()
	if insert && in.HiddifySettingsJson != "" {
		settings := db.GetTable[hcommon.AppSettings]()
		settings.UpdateInsert(&hcommon.AppSettings{
			Id:    "HiddifySettingsJson",
			Value: in.HiddifySettingsJson,
		})
	}
	useSettings(options)
	return &CoreInfoResponse{}, nil
}

func useSettings(options *config.HiddifyOptions) {
	static.HiddifyOptions.Store(options)
	applyLogLevel(options.LogLevel)
	scheduleLogLevelEnd(options)
}

func restoreHiddifySettings(settings string) error {
	options := config.DefaultHiddifyOptions()
	err := readHiddifySettings(settings, options)
	settingsChange.Lock()
	defer settingsChange.Unlock()
	useSettings(options)
	return err
}

func readHiddifySettings(settings string, options *config.HiddifyOptions) error {
	return json.Unmarshal([]byte(settings), options)
}

func (s *CoreService) GenerateConfig(ctx context.Context, in *GenerateConfigRequest) (*GenerateConfigResponse, error) {
	return GenerateConfig(BaseContext(nil), in)
}

func GenerateConfig(ctx context.Context, in *GenerateConfigRequest) (response *GenerateConfigResponse, err error) {
	defer config.DeferPanicToError("generateConfig", func(recovered error) {
		Log(LogLevel_ERROR, LogType_CONFIG, recovered.Error())
		response, err = nil, recovered
	})
	hopt := static.settings()
	if hopt == nil {
		hopt = config.DefaultHiddifyOptions()
	}
	cfg, err := config.ParseBuildConfigBytes(ctx, hopt, &config.ReadOptions{Path: in.Path})
	if err != nil {
		return nil, err
	}
	return &GenerateConfigResponse{
		ConfigContent: string(cfg),
	}, nil
}

func removeTunnelIfNeeded(options *option.Options) (tuninb *option.TunInboundOptions) {
	if hutils.TunAllowed() {
		return nil
	}
	newInbounds := make([]option.Inbound, 0, len(options.Inbounds))
	for _, inb := range options.Inbounds {
		if inb.Type == C.TypeTun {
			if d, ok := inb.Options.(*option.TunInboundOptions); ok && d != nil {
				tuninb = d
			} else if d, ok := inb.Options.(option.TunInboundOptions); ok {
				copyD := d
				tuninb = &copyD
			}
		} else {
			newInbounds = append(newInbounds, inb)
		}
	}
	options.Inbounds = newInbounds
	return tuninb
}
