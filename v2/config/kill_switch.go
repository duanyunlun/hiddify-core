package config

import (
	"net/netip"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
)

var TunAddresses = []netip.Prefix{
	netip.MustParsePrefix("172.19.0.1/28"),
	netip.MustParsePrefix("fdfe:dcba:9876::1/126"),
}

func TunDNSAddress() netip.Addr {
	return TunAddresses[0].Addr().Next()
}

const KillSwitchTunName = "hiddify-tun"

const KillSwitchMark uint32 = 0x4869

var KillSwitchMarks = []uint32{KillSwitchMark, tun.DefaultAutoRedirectOutputMark}

const KillSwitchTunnelMark uint32 = tun.DefaultAutoRedirectInputMark

func killSwitchFirewall(hopts *HiddifyOptions) bool {
	return C.IsLinux && !C.IsAndroid && hopts.EnableTun && hopts.KillSwitch && hopts.KillSwitchFirewall
}

func setKillSwitchTun(tunOptions *option.TunInboundOptions, hopts *HiddifyOptions) {
	if killSwitchFirewall(hopts) {
		tunOptions.InterfaceName = KillSwitchTunName
	}
}
