package hcore

import (
	"math"
	"os"
	"runtime/debug"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/libbox"
)

var appVersion, appMarketingVersion string

func SetAppVersion(version, marketingVersion string) {
	appVersion, appMarketingVersion = version, marketingVersion
}

func SetMemoryLimit(enabled bool) {
	if enabled && deviceMemoryLimit > 0 {
		debug.SetMemoryLimit(deviceMemoryLimit * 3 / 4)
		return
	}
	debug.SetMemoryLimit(math.MaxInt64)
}

func inNetworkExtension(ios bool, platform libbox.PlatformInterface) bool {
	return ios && platform != nil && platform.UnderNetworkExtension()
}

func inIOSSimulator(ios bool) bool {
	return ios && os.Getenv("SIMULATOR_DEVICE_NAME") != ""
}

func extensionLimits(ios bool, platform libbox.PlatformInterface) bool {
	return inNetworkExtension(ios, platform) || inIOSSimulator(ios)
}

var oomKillerEnabled = func() bool {
	return extensionLimits(C.IsIos, static.globalPlatformInterface)
}

func startOOMRecorder() {}

func closeOOMRecorder() error { return nil }
