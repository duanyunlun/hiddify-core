package ffi

import (
	"context"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/experimental/libbox"
)

// PlatformInterface keeps the exact contract expected by hiddify-app's Kotlin/Swift bindings.
// Internally, platformAdapter translates it to official upstream sing-box libbox.PlatformInterface.
type PlatformInterface interface {
	LocalDNSTransport() LocalDNSTransport
	UsePlatformAutoDetectInterfaceControl() bool
	AutoDetectInterfaceControl(fd int32) error
	OpenTun(options TunOptions) (int32, error)
	FindConnectionOwner(ipProtocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32) (ConnectionOwner, error)
	StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error
	CloseDefaultInterfaceMonitor(listener InterfaceUpdateListener) error
	GetInterfaces() ([]NetworkInterface, error)
	UnderNetworkExtension() bool
	UnderAppStore() bool
	IncludeAllNetworks() bool
	ReadWIFIState() WIFIState
	SystemCertificates() []string
	ClearDNSCache()
	SendNotification(notification Notification) error
	CancelNotification(identifier string, typeID int32) error
	StartNeighborMonitor(listener NeighborUpdateListener) error
	CloseNeighborMonitor(listener NeighborUpdateListener) error
	RegisterMyInterface(name string)
	UsePlatformShell() bool
	CheckPlatformShell() error
	OpenShellSession(user PlatformUser, command string, environ []string, term string, rows int32, cols int32) (ShellSession, error)
	LookupUser(username string) (PlatformUser, error)
	LookupSFTPServer() (string, error)
	ReadSystemSSHHostKey() (string, error)
	TailscaleHostname() string
	UsePlatformBridge() bool
	CreateBridge(options BridgeOptions) (BridgeSession, error)
	UsePlatformAutoRedirect() bool
	CreateAutoRedirect(options []byte, handler AutoRedirectHandler) (AutoRedirectSession, error)
}

const (
	InterfaceTypeWIFI     = libbox.InterfaceTypeWIFI
	InterfaceTypeCellular = libbox.InterfaceTypeCellular
	InterfaceTypeEthernet = libbox.InterfaceTypeEthernet
	InterfaceTypeOther    = libbox.InterfaceTypeOther

	DNSModeDisabled = libbox.DNSModeDisabled
	DNSModeNative   = libbox.DNSModeNative
	DNSModeHijack   = libbox.DNSModeHijack
)

type LocalDNSExchangeResult struct {
	Message []byte
	Rcode   int32
	Errno   int32
}

type LocalDNSLookupResult struct {
	Addresses []string
	Rcode     int32
	Errno     int32
}

type LocalDNSTransport interface {
	Raw() bool
	Lookup(ctx context.Context, network string, domain string) (LocalDNSLookupResult, error)
	Exchange(ctx context.Context, message []byte) (LocalDNSExchangeResult, error)
}

type RoutePrefix struct {
	Address string
	Prefix  int32
	Mask    string
}

type TunOptions struct {
	Inet4Address             []RoutePrefix
	Inet6Address             []RoutePrefix
	DNSMode                  string
	DNSServerAddress         []string
	MTU                      int32
	AutoRoute                bool
	StrictRoute              bool
	Inet4RouteAddress        []RoutePrefix
	Inet6RouteAddress        []RoutePrefix
	Inet4RouteExcludeAddress []RoutePrefix
	Inet6RouteExcludeAddress []RoutePrefix
	Inet4RouteRange          []RoutePrefix
	Inet6RouteRange          []RoutePrefix
	IncludePackage           []string
	ExcludePackage           []string
	HTTPProxyEnabled         bool
	HTTPProxyServer          string
	HTTPProxyServerPort      int32
	HTTPProxyBypassDomain    []string
	HTTPProxyMatchDomain     []string
}

type ConnectionOwner struct {
	UserId              int32
	UserName            string
	ProcessPath         string
	ProcessPaths        []string
	AndroidPackageNames []string
}

type InterfaceUpdateListener interface {
	UpdateDefaultInterface(interfaceName string, interfaceIndex int32, isExpensive bool, isConstrained bool)
	UpdateNetworkPath(networkPath string)
}

type NetworkInterface struct {
	Index           int32
	MTU             int32
	Name            string
	Addresses       []string
	Flags           int32
	Type            int32
	DNSServer       []string
	DNSSearchDomain []string
	Gateway         []string
	Metered         bool
}

type WIFIState struct {
	SSID  string
	BSSID string
}

type Notification struct {
	Identifier string
	TypeName   string
	TypeID     int32
	Title      string
	Subtitle   string
	Body       string
	OpenURL    string
}

type NeighborEntry struct {
	Address    string
	MacAddress string
	Hostname   string
}

type NeighborUpdateListener interface {
	UpdateNeighborTable(entries []NeighborEntry)
}

type PlatformUser struct {
	Username string
	Uid      int32
	Gid      int32
	HomeDir  string
	Shell    string
	Groups   []int32
}

type ShellSession interface {
	MasterFD() int32
	StderrFD() int32
	Resize(rows int32, cols int32) error
	Signal(signal int32) error
	WaitExit() (int32, error)
	Close() error
}

type BridgeOptions struct {
	BridgeName string
	MTU        int32
	Inet4Port  string
	Inet6Port  string
	Interface  string
	RuleIndex  int32
	RouteTable int32
}

type BridgeSession interface {
	FileDescriptor() int32
	Name() string
	Inet6Active() bool
	SetEgress(interfaceName string) error
	Close() error
}

type AutoRedirectHandler interface {
	JudgeFlowFileDescriptor() (int32, error)
	RedirectListenerFileDescriptor() (int32, error)
	RouteAddressSetFileDescriptor() (int32, error)
	WriteLog(level int32, message string)
}

type AutoRedirectSession interface {
	Close() error
	UpdateRouteAddressSet() error
}

func wrapPlatform(platform PlatformInterface) libbox.PlatformInterface {
	if platform == nil {
		return nil
	}
	return &platformAdapter{platform: platform}
}

type platformAdapter struct {
	platform PlatformInterface
	access   sync.Mutex
	neighbor map[libbox.NeighborUpdateListener]*neighborListener
}

var _ libbox.PlatformInterface = (*platformAdapter)(nil)

func (p *platformAdapter) LocalDNSTransport() libbox.LocalDNSTransport {
	transport := p.platform.LocalDNSTransport()
	if transport == nil {
		return nil
	}
	return &dnsTransport{transport: transport}
}

func (p *platformAdapter) UsePlatformAutoDetectInterfaceControl() bool {
	return p.platform.UsePlatformAutoDetectInterfaceControl()
}

func (p *platformAdapter) AutoDetectInterfaceControl(fd int32) error {
	return p.platform.AutoDetectInterfaceControl(fd)
}

func (p *platformAdapter) OpenTun(options libbox.TunOptions) (int32, error) {
	dnsMode := ""
	if box := options.GetDNSMode(); box != nil {
		dnsMode = box.Value
	}
	dnsServers, err := options.GetDNSServerAddress()
	if err != nil {
		return 0, err
	}
	return p.platform.OpenTun(TunOptions{
		Inet4Address:             readRoutePrefixes(options.GetInet4Address()),
		Inet6Address:             readRoutePrefixes(options.GetInet6Address()),
		DNSMode:                  dnsMode,
		DNSServerAddress:         readStrings(dnsServers),
		MTU:                      options.GetMTU(),
		AutoRoute:                options.GetAutoRoute(),
		StrictRoute:              options.GetStrictRoute(),
		Inet4RouteAddress:        readRoutePrefixes(options.GetInet4RouteAddress()),
		Inet6RouteAddress:        readRoutePrefixes(options.GetInet6RouteAddress()),
		Inet4RouteExcludeAddress: readRoutePrefixes(options.GetInet4RouteExcludeAddress()),
		Inet6RouteExcludeAddress: readRoutePrefixes(options.GetInet6RouteExcludeAddress()),
		Inet4RouteRange:          readRoutePrefixes(options.GetInet4RouteRange()),
		Inet6RouteRange:          readRoutePrefixes(options.GetInet6RouteRange()),
		IncludePackage:           readStrings(options.GetIncludePackage()),
		ExcludePackage:           readStrings(options.GetExcludePackage()),
		HTTPProxyEnabled:         options.IsHTTPProxyEnabled(),
		HTTPProxyServer:          options.GetHTTPProxyServer(),
		HTTPProxyServerPort:      options.GetHTTPProxyServerPort(),
		HTTPProxyBypassDomain:    readStrings(options.GetHTTPProxyBypassDomain()),
		HTTPProxyMatchDomain:     readStrings(options.GetHTTPProxyMatchDomain()),
	})
}

func (p *platformAdapter) FindConnectionOwner(ipProtocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32) (*libbox.ConnectionOwner, error) {
	owner, err := p.platform.FindConnectionOwner(ipProtocol, sourceAddress, sourcePort, destinationAddress, destinationPort)
	if err != nil {
		return nil, err
	}
	out := &libbox.ConnectionOwner{
		UserId:      owner.UserId,
		UserName:    owner.UserName,
		ProcessPath: owner.ProcessPath,
	}
	if len(owner.AndroidPackageNames) > 0 {
		out.SetAndroidPackageNames(&sliceStringIterator{values: owner.AndroidPackageNames})
	}
	return out, nil
}

func (p *platformAdapter) StartDefaultInterfaceMonitor(listener libbox.InterfaceUpdateListener) error {
	return p.platform.StartDefaultInterfaceMonitor(listener)
}

func (p *platformAdapter) CloseDefaultInterfaceMonitor(listener libbox.InterfaceUpdateListener) error {
	return p.platform.CloseDefaultInterfaceMonitor(listener)
}

func (p *platformAdapter) GetInterfaces() (libbox.NetworkInterfaceIterator, error) {
	interfaces, err := p.platform.GetInterfaces()
	if err != nil {
		return nil, err
	}
	result := make([]*libbox.NetworkInterface, len(interfaces))
	for i, iface := range interfaces {
		result[i] = &libbox.NetworkInterface{
			Index:     iface.Index,
			MTU:       iface.MTU,
			Name:      iface.Name,
			Addresses: &sliceStringIterator{values: iface.Addresses},
			Flags:     iface.Flags,
			Type:      iface.Type,
			DNSServer: &sliceStringIterator{values: iface.DNSServer},
			Gateway:   &sliceStringIterator{values: iface.Gateway},
			Metered:   iface.Metered,
		}
	}
	return &sliceInterfaceIterator{values: result}, nil
}

func (p *platformAdapter) UnderNetworkExtension() bool { return p.platform.UnderNetworkExtension() }
func (p *platformAdapter) UnderAppStore() bool         { return p.platform.UnderAppStore() }
func (p *platformAdapter) IncludeAllNetworks() bool    { return p.platform.IncludeAllNetworks() }

func (p *platformAdapter) ReadWIFIState() *libbox.WIFIState {
	state := p.platform.ReadWIFIState()
	return libbox.NewWIFIState(state.SSID, state.BSSID)
}

func (p *platformAdapter) ClearDNSCache() { p.platform.ClearDNSCache() }

func (p *platformAdapter) SendNotification(notification *libbox.Notification) error {
	if notification == nil {
		return nil
	}
	return p.platform.SendNotification(Notification(*notification))
}

func (p *platformAdapter) CancelNotification(identifier string, typeID int32) error {
	return p.platform.CancelNotification(identifier, typeID)
}

func (p *platformAdapter) StartNeighborMonitor(listener libbox.NeighborUpdateListener) error {
	p.access.Lock()
	if p.neighbor == nil {
		p.neighbor = make(map[libbox.NeighborUpdateListener]*neighborListener)
	}
	wrapper, loaded := p.neighbor[listener]
	if !loaded {
		wrapper = &neighborListener{listener: listener}
		p.neighbor[listener] = wrapper
	}
	p.access.Unlock()
	return p.platform.StartNeighborMonitor(wrapper)
}

func (p *platformAdapter) CloseNeighborMonitor(listener libbox.NeighborUpdateListener) error {
	p.access.Lock()
	wrapper, loaded := p.neighbor[listener]
	delete(p.neighbor, listener)
	p.access.Unlock()
	if !loaded {
		wrapper = &neighborListener{listener: listener}
	}
	return p.platform.CloseNeighborMonitor(wrapper)
}

func (p *platformAdapter) RegisterMyInterface(name string) { p.platform.RegisterMyInterface(name) }
func (p *platformAdapter) UsePlatformShell() bool          { return p.platform.UsePlatformShell() }
func (p *platformAdapter) CheckPlatformShell() error       { return p.platform.CheckPlatformShell() }

func (p *platformAdapter) OpenShellSession(user *libbox.PlatformUser, command string, environ libbox.StringIterator, term string, rows int32, cols int32) (libbox.ShellSession, error) {
	var pu PlatformUser
	if user != nil {
		pu = PlatformUser{
			Username: user.Username,
			Uid:      user.Uid,
			Gid:      user.Gid,
			HomeDir:  user.HomeDir,
			Shell:    user.Shell,
			Groups:   readInt32s(user.Groups()),
		}
	}
	session, err := p.platform.OpenShellSession(pu, command, readStrings(environ), term, rows, cols)
	if err != nil || session == nil {
		return nil, err
	}
	return session, nil
}

func (p *platformAdapter) LookupUser(username string) (*libbox.PlatformUser, error) {
	user, err := p.platform.LookupUser(username)
	if err != nil {
		return nil, err
	}
	out := &libbox.PlatformUser{
		Username: user.Username,
		Uid:      user.Uid,
		Gid:      user.Gid,
		HomeDir:  user.HomeDir,
		Shell:    user.Shell,
	}
	if len(user.Groups) > 0 {
		out.SetGroups(&sliceInt32Iterator{values: user.Groups})
	}
	return out, nil
}

func (p *platformAdapter) LookupSFTPServer() (string, error) { return p.platform.LookupSFTPServer() }
func (p *platformAdapter) ReadSystemSSHHostKey() (string, error) {
	return p.platform.ReadSystemSSHHostKey()
}
func (p *platformAdapter) TailscaleHostname() string { return p.platform.TailscaleHostname() }
func (p *platformAdapter) UsePlatformBridge() bool   { return p.platform.UsePlatformBridge() }

func (p *platformAdapter) CreateBridge(options *libbox.BridgeOptions) (libbox.BridgeSession, error) {
	if options == nil {
		return nil, nil
	}
	session, err := p.platform.CreateBridge(BridgeOptions(*options))
	if err != nil || session == nil {
		return nil, err
	}
	return session, nil
}

type dnsTransport struct {
	transport LocalDNSTransport
}

func (t *dnsTransport) Raw() bool { return t.transport.Raw() }

func (t *dnsTransport) Lookup(ctx *libbox.ExchangeContext, network string, domain string) error {
	result, err := t.transport.Lookup(context.Background(), network, domain)
	if err != nil {
		return err
	}
	if result.Errno != 0 {
		ctx.ErrnoCode(result.Errno)
		return nil
	}
	if result.Rcode != 0 {
		ctx.ErrorCode(result.Rcode)
		return nil
	}
	ctx.Success(strings.Join(result.Addresses, "\n"))
	return nil
}

func (t *dnsTransport) Exchange(ctx *libbox.ExchangeContext, message []byte) error {
	result, err := t.transport.Exchange(context.Background(), message)
	if err != nil {
		return err
	}
	if result.Errno != 0 {
		ctx.ErrnoCode(result.Errno)
		return nil
	}
	if result.Rcode != 0 {
		ctx.ErrorCode(result.Rcode)
		return nil
	}
	ctx.RawSuccess(result.Message)
	return nil
}

type neighborListener struct {
	listener libbox.NeighborUpdateListener
}

func (l *neighborListener) UpdateNeighborTable(entries []NeighborEntry) {
	result := make([]*libbox.NeighborEntry, len(entries))
	for i, entry := range entries {
		e := libbox.NeighborEntry(entry)
		result[i] = &e
	}
	l.listener.UpdateNeighborTable(&sliceNeighborIterator{values: result})
}

type sliceStringIterator struct {
	values []string
}

func (i *sliceStringIterator) Len() int32   { return int32(len(i.values)) }
func (i *sliceStringIterator) HasNext() bool { return len(i.values) > 0 }
func (i *sliceStringIterator) Next() string {
	if len(i.values) == 0 {
		return ""
	}
	v := i.values[0]
	i.values = i.values[1:]
	return v
}

type sliceInt32Iterator struct {
	values []int32
}

func (i *sliceInt32Iterator) Len() int32    { return int32(len(i.values)) }
func (i *sliceInt32Iterator) HasNext() bool { return len(i.values) > 0 }
func (i *sliceInt32Iterator) Next() int32 {
	if len(i.values) == 0 {
		return 0
	}
	v := i.values[0]
	i.values = i.values[1:]
	return v
}

type sliceInterfaceIterator struct {
	values []*libbox.NetworkInterface
}

func (i *sliceInterfaceIterator) HasNext() bool { return len(i.values) > 0 }
func (i *sliceInterfaceIterator) Next() *libbox.NetworkInterface {
	if len(i.values) == 0 {
		return nil
	}
	v := i.values[0]
	i.values = i.values[1:]
	return v
}

type sliceNeighborIterator struct {
	values []*libbox.NeighborEntry
}

func (i *sliceNeighborIterator) HasNext() bool { return len(i.values) > 0 }
func (i *sliceNeighborIterator) Next() *libbox.NeighborEntry {
	if len(i.values) == 0 {
		return nil
	}
	v := i.values[0]
	i.values = i.values[1:]
	return v
}

func readStrings(it libbox.StringIterator) []string {
	if it == nil {
		return nil
	}
	var out []string
	for it.HasNext() {
		out = append(out, it.Next())
	}
	return out
}

func readInt32s(it libbox.Int32Iterator) []int32 {
	if it == nil {
		return nil
	}
	var out []int32
	for it.HasNext() {
		out = append(out, it.Next())
	}
	return out
}

func readRoutePrefixes(it libbox.RoutePrefixIterator) []RoutePrefix {
	if it == nil {
		return nil
	}
	var out []RoutePrefix
	for it.HasNext() {
		p := it.Next()
		if p != nil {
			out = append(out, RoutePrefix{
				Address: p.Address(),
				Prefix:  p.Prefix(),
				Mask:    p.Mask(),
			})
		}
	}
	return out
}
