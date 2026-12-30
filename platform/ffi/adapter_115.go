//go:build singbox_beta

package ffi

import (
	"context"

	"github.com/sagernet/sing-box/experimental/libbox"
)

func wrapPlatform(platform PlatformInterface) libbox.PlatformInterface {
	if platform == nil {
		return nil
	}
	return &platformAdapter115{platform: platform}
}

type platformAdapter115 struct {
	platform PlatformInterface
}

var _ libbox.PlatformInterface = (*platformAdapter115)(nil)

func (p *platformAdapter115) LocalDNSTransport() libbox.LocalDNSTransport {
	t := p.platform.LocalDNSTransport()
	if t == nil {
		return nil
	}
	return &dnsTransport115{transport: t}
}

func (p *platformAdapter115) UsePlatformAutoDetectInterfaceControl() bool {
	return p.platform.UsePlatformAutoDetectInterfaceControl()
}

func (p *platformAdapter115) AutoDetectInterfaceControl(fd int32) error {
	return p.platform.AutoDetectInterfaceControl(fd)
}

func (p *platformAdapter115) OpenTun(options libbox.TunOptions) (int32, error) {
	return p.platform.OpenTun(TunOptions{
		Inet4Address:             convertRoutePrefixes(options.Inet4Address),
		Inet6Address:             convertRoutePrefixes(options.Inet6Address),
		DNSMode:                  options.DNSMode,
		DNSServerAddress:         options.DNSServerAddress,
		MTU:                      options.MTU,
		AutoRoute:                options.AutoRoute,
		StrictRoute:              options.StrictRoute,
		Inet4RouteAddress:        convertRoutePrefixes(options.Inet4RouteAddress),
		Inet6RouteAddress:        convertRoutePrefixes(options.Inet6RouteAddress),
		Inet4RouteExcludeAddress: convertRoutePrefixes(options.Inet4RouteExcludeAddress),
		Inet6RouteExcludeAddress: convertRoutePrefixes(options.Inet6RouteExcludeAddress),
		Inet4RouteRange:          convertRoutePrefixes(options.Inet4RouteRange),
		Inet6RouteRange:          convertRoutePrefixes(options.Inet6RouteRange),
		IncludePackage:           options.IncludePackage,
		ExcludePackage:           options.ExcludePackage,
		HTTPProxyEnabled:         options.HTTPProxyEnabled,
		HTTPProxyServer:          options.HTTPProxyServer,
		HTTPProxyServerPort:      options.HTTPProxyServerPort,
		HTTPProxyBypassDomain:    options.HTTPProxyBypassDomain,
		HTTPProxyMatchDomain:     options.HTTPProxyMatchDomain,
	})
}

func (p *platformAdapter115) FindConnectionOwner(ipProtocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32) (libbox.ConnectionOwner, error) {
	owner, err := p.platform.FindConnectionOwner(ipProtocol, sourceAddress, sourcePort, destinationAddress, destinationPort)
	return libbox.ConnectionOwner(owner), err
}

func (p *platformAdapter115) StartDefaultInterfaceMonitor(listener libbox.InterfaceUpdateListener) error {
	return p.platform.StartDefaultInterfaceMonitor(listener)
}

func (p *platformAdapter115) CloseDefaultInterfaceMonitor(listener libbox.InterfaceUpdateListener) error {
	return p.platform.CloseDefaultInterfaceMonitor(listener)
}

func (p *platformAdapter115) GetInterfaces() ([]libbox.NetworkInterface, error) {
	interfaces, err := p.platform.GetInterfaces()
	if err != nil {
		return nil, err
	}
	out := make([]libbox.NetworkInterface, len(interfaces))
	for i, iface := range interfaces {
		out[i] = libbox.NetworkInterface(iface)
	}
	return out, nil
}

func (p *platformAdapter115) UnderNetworkExtension() bool { return p.platform.UnderNetworkExtension() }
func (p *platformAdapter115) UnderAppStore() bool         { return p.platform.UnderAppStore() }
func (p *platformAdapter115) IncludeAllNetworks() bool    { return p.platform.IncludeAllNetworks() }
func (p *platformAdapter115) ReadWIFIState() libbox.WIFIState {
	return libbox.WIFIState(p.platform.ReadWIFIState())
}
func (p *platformAdapter115) ClearDNSCache() { p.platform.ClearDNSCache() }
func (p *platformAdapter115) SendNotification(notification libbox.Notification) error {
	return p.platform.SendNotification(Notification(notification))
}
func (p *platformAdapter115) CancelNotification(identifier string, typeID int32) error {
	return p.platform.CancelNotification(identifier, typeID)
}
func (p *platformAdapter115) StartNeighborMonitor(listener libbox.NeighborUpdateListener) error {
	return p.platform.StartNeighborMonitor(&neighborListener115{listener: listener})
}
func (p *platformAdapter115) CloseNeighborMonitor(listener libbox.NeighborUpdateListener) error {
	if listener == nil {
		return p.platform.CloseNeighborMonitor(nil)
	}
	return p.platform.CloseNeighborMonitor(&neighborListener115{listener: listener})
}
func (p *platformAdapter115) RegisterMyInterface(name string) { p.platform.RegisterMyInterface(name) }
func (p *platformAdapter115) UsePlatformShell() bool          { return p.platform.UsePlatformShell() }
func (p *platformAdapter115) CheckPlatformShell() error       { return p.platform.CheckPlatformShell() }
func (p *platformAdapter115) OpenShellSession(user libbox.PlatformUser, command string, environ []string, term string, rows int32, cols int32) (libbox.ShellSession, error) {
	return p.platform.OpenShellSession(PlatformUser(user), command, environ, term, rows, cols)
}
func (p *platformAdapter115) LookupUser(username string) (libbox.PlatformUser, error) {
	user, err := p.platform.LookupUser(username)
	return libbox.PlatformUser(user), err
}
func (p *platformAdapter115) LookupSFTPServer() (string, error) { return p.platform.LookupSFTPServer() }
func (p *platformAdapter115) ReadSystemSSHHostKey() (string, error) {
	return p.platform.ReadSystemSSHHostKey()
}
func (p *platformAdapter115) DeviceHostname() string  { return p.platform.TailscaleHostname() }
func (p *platformAdapter115) UsePlatformBridge() bool { return p.platform.UsePlatformBridge() }
func (p *platformAdapter115) CreateBridge(options libbox.BridgeOptions) (libbox.BridgeSession, error) {
	return p.platform.CreateBridge(BridgeOptions(options))
}
func (p *platformAdapter115) UsePlatformAutoRedirect() bool { return p.platform.UsePlatformAutoRedirect() }
func (p *platformAdapter115) CreateAutoRedirect(options []byte, handler libbox.AutoRedirectHandler) (libbox.AutoRedirectSession, error) {
	return p.platform.CreateAutoRedirect(options, &autoRedirectHandler115{handler: handler})
}

type dnsTransport115 struct {
	transport LocalDNSTransport
}

func (t *dnsTransport115) Raw() bool { return t.transport.Raw() }
func (t *dnsTransport115) Lookup(ctx context.Context, network string, domain string) (libbox.LocalDNSLookupResult, error) {
	res, err := t.transport.Lookup(ctx, network, domain)
	return libbox.LocalDNSLookupResult(res), err
}
func (t *dnsTransport115) Exchange(ctx context.Context, message []byte) (libbox.LocalDNSExchangeResult, error) {
	res, err := t.transport.Exchange(ctx, message)
	return libbox.LocalDNSExchangeResult(res), err
}

type neighborListener115 struct {
	listener libbox.NeighborUpdateListener
}

func (l *neighborListener115) UpdateNeighborTable(entries []NeighborEntry) {
	if l.listener == nil {
		return
	}
	out := make([]libbox.NeighborEntry, len(entries))
	for i, e := range entries {
		out[i] = libbox.NeighborEntry(e)
	}
	l.listener.UpdateNeighborTable(out)
}

type autoRedirectHandler115 struct {
	handler libbox.AutoRedirectHandler
}

func (h *autoRedirectHandler115) JudgeFlowFileDescriptor() (int32, error) {
	return h.handler.JudgeFlowFileDescriptor()
}
func (h *autoRedirectHandler115) RedirectListenerFileDescriptor() (int32, error) {
	return h.handler.RedirectListenerFileDescriptor()
}
func (h *autoRedirectHandler115) RouteAddressSetFileDescriptor() (int32, error) {
	return h.handler.RouteAddressSetFileDescriptor()
}
func (h *autoRedirectHandler115) WriteLog(level int32, message string) {
	h.handler.WriteLog(level, message)
}

func convertRoutePrefixes(in []libbox.RoutePrefix) []RoutePrefix {
	if len(in) == 0 {
		return nil
	}
	out := make([]RoutePrefix, len(in))
	for i, p := range in {
		out[i] = RoutePrefix(p)
	}
	return out
}
