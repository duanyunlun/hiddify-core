package ffi

import (
	"context"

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
