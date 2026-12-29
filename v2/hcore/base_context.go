package hcore

import (
	"context"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/experimental/libbox"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing/service/filemanager"
)

// BaseContext constructs a sing-box context with all official upstream registries
// registered and filemanager configured for the current working/temp directories.
// On mobile/Apple platforms where a libbox.PlatformInterface is provided,
// libbox.NewCommandServer manages the platform-bound context internally.
func BaseContext(_ libbox.PlatformInterface) context.Context {
	ctx := context.Background()
	if sWorkingPath != "" || sTempPath != "" {
		ctx = filemanager.WithDefault(ctx, sWorkingPath, sTempPath, sUserID, sGroupID)
	}
	return box.Context(
		ctx,
		include.InboundRegistry(),
		include.OutboundRegistry(),
		include.EndpointRegistry(),
		include.DNSTransportRegistry(),
		include.ServiceRegistry(),
		include.CertificateProviderRegistry(),
	)
}
