package hcore

import (
	"context"
	"fmt"

	"github.com/hiddify/hiddify-core/v2/hcommon"
	"github.com/hiddify/hiddify-core/v2/hcommon/constants"
	C "github.com/sagernet/sing-box/constant"
)

// GetCoreVersion tells which core the app talks to, including the official sing-box version.
func (s *CoreService) GetCoreVersion(ctx context.Context, _ *hcommon.Empty) (*CoreVersionResponse, error) {
	return &CoreVersionResponse{
		Version: fmt.Sprintf("%s (sing-box %s)", constants.Version, C.Version),
		Commit:  constants.Commit(),
	}, nil
}
