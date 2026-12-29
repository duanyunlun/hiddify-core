//go:build singbox_beta

package hcore

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/experimental/libbox"
)

func connectionProcessName(process *adapter.ConnectionOwner) string {
	if process == nil {
		return ""
	}
	if len(process.ProcessPaths) > 0 && process.ProcessPaths[0] != "" {
		return process.ProcessPaths[0]
	}
	if len(process.PackageNames) > 0 {
		return process.PackageNames[0]
	}
	return ""
}

func (*libboxCommandHandler) GetSystemProxyStatus() (libbox.SystemProxyStatus, error) {
	return libbox.SystemProxyStatus{}, nil
}

func setupLibbox(opts libbox.SetupOptions) error {
	return libbox.Setup(opts)
}

func startOrReloadCommandServer(cs *libbox.CommandServer, configStr string) error {
	return cs.StartOrReloadService(configStr, libbox.OverrideOptions{})
}
