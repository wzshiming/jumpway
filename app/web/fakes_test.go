package web

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/wzshiming/bored/client"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/app/supervisor"
	"github.com/wzshiming/jumpway/app/traffic"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// fakeRuntime stands in for the controller: it counts reloads and records what it was asked to explain and select.
type fakeRuntime struct {
	// dir is the config directory.
	dir     string
	reloads int
	err     error
	status  appapi.Status
	// explained are the settings ExplainTUN and ExplainTPROXY were asked about.
	explained []any
	// selected are the selections SelectMode, SelectLanguage and SetStartup were asked for, as "mode=rule",
	// "language=code" and "startup=enabled".
	selected []string
	// selectErr is what SelectMode, SelectLanguage and SetStartup return.
	selectErr error
	// lists is what Lists returns, and refreshed the lists RefreshList was asked for.
	lists     []client.List
	refreshed []string
	// hostsFiles is what HostsFiles returns, and refreshedHosts the DNS RefreshHostsFiles was asked for.
	hostsFiles     []client.List
	refreshedHosts []string
}

func (fake *fakeRuntime) HostsFiles() []client.List { return fake.hostsFiles }

func (fake *fakeRuntime) RefreshHostsFiles(name string) error {
	if !slices.ContainsFunc(fake.hostsFiles, func(status client.List) bool { return status.Name == name }) {
		return fmt.Errorf("DNS %q has no hosts files", name)
	}
	fake.refreshedHosts = append(fake.refreshedHosts, name)
	return nil
}

func (fake *fakeRuntime) Lists() []client.List { return fake.lists }

func (fake *fakeRuntime) TraceRoute(_ context.Context, routes []config.Route, network, address, protocol string) (api.RouteTrace, error) {
	if address == "" {
		return api.RouteTrace{}, fmt.Errorf("address is empty")
	}
	return api.RouteTrace{Path: []int{len(routes) - 1}, Network: network, Protocol: protocol, Domain: address, Port: 443}, nil
}

// Locate answers fixed locations, and what no other one is of like a runtime that resolves no other name.
func (fake *fakeRuntime) Locate(addresses []string) map[string]client.Located {
	google := client.Located{Status: client.LocatedFound, Location: client.Location{Country: "US", ASN: 15169}, Org: "Google LLC"}
	named, unnamed, resolved := google, google, google
	named.IP, named.Names = "8.8.8.8", []string{"dns.google"}
	unnamed.IP, unnamed.NamesPending = "1.1.1.1", true
	resolved.IP, resolved.Resolved = "8.8.8.8", []string{"192.168.1.1", "8.8.8.8"}
	local := client.Located{Status: client.LocatedFound, IP: "10.0.0.1", Location: client.Location{Private: true}, Names: []string{"nas.lan"}}
	located := map[string]client.Located{}
	for _, address := range addresses {
		known, ok := map[string]client.Located{
			"8.8.8.8": named, "1.1.1.1": unnamed, "dns.google": resolved, "10.0.0.1": local,
			"203.0.113.9":  {Status: client.LocatedFailed, IP: "203.0.113.9", Error: "download: connection reset"},
			"nx.example":   {Status: client.LocatedFailed, Error: "no such host"},
			"slow.example": {Status: client.LocatedPending},
			// As while no runtime runs.
			"9.9.9.9": {Status: client.LocatedPending, NamesPending: true}, "::1": {Status: client.LocatedPending, NamesPending: true},
			"192.168.1.1": {Status: client.LocatedPending, NamesPending: true},
		}[address]
		if ok {
			located[address] = known
		}
	}
	return located
}

func (fake *fakeRuntime) GeoIP() client.GeoIP {
	return client.GeoIP{State: client.GeoIPFailed, Error: "download: connection reset"}
}

func (fake *fakeRuntime) RefreshList(name string) error {
	if !slices.ContainsFunc(fake.lists, func(status client.List) bool { return status.Name == name }) {
		return fmt.Errorf("list %q not found", name)
	}
	fake.refreshed = append(fake.refreshed, name)
	return nil
}

func (fake *fakeRuntime) SelectMode(mode, name string) error {
	fake.selected = append(fake.selected, mode+"="+name)
	return fake.selectErr
}

func (fake *fakeRuntime) SelectLanguage(code string) error {
	fake.selected = append(fake.selected, "language="+code)
	return fake.selectErr
}

func (fake *fakeRuntime) SetStartup(enabled bool) error {
	fake.selected = append(fake.selected, "startup="+strconv.FormatBool(enabled))
	return fake.selectErr
}

func (fake *fakeRuntime) ExplainTUN(settings config.TUN) (api.TUNExplanation, error) {
	fake.explained = append(fake.explained, settings)
	return api.TUNExplanation{Routes: []string{"0.0.0.0/0"}, Process: api.ProcessRules{Rules: []api.ProcessRule{{Rule: "udp->53", Action: "capture", Network: "udp", Ports: []string{"53"}}}, Sets: []api.ProcessSet{}}}, nil
}

func (fake *fakeRuntime) ExplainTPROXY(settings config.TPROXY) (api.TPROXYExplanation, error) {
	fake.explained = append(fake.explained, settings)
	return api.TPROXYExplanation{
		Backend:  "pf",
		Sockets:  []api.TPROXYSocket{{Network: "tcp", Port: 65001, Families: []string{"IPv4"}}},
		Rules:    []api.TPROXYRule{{Rule: api.ProcessRule{Rule: "tcp", Action: "capture", Network: "tcp"}, Networks: []string{"tcp"}, Action: "capture", Port: 65001, Families: []string{"IPv4"}}},
		Sets:     []api.TPROXYSet{},
		Process:  []api.TPROXYProcess{{Families: []string{"IPv4"}, Rules: api.ProcessRules{Rules: []api.ProcessRule{}, Sets: []api.ProcessSet{}}}},
		Families: []api.TPROXYFamily{{Family: "IPv4", System: []api.TPROXYPart{{Command: "pfctl", Text: "rdr"}}}},
	}, nil
}

func (fake *fakeRuntime) CopyCommands(conf settings.SystemProxy, name string) appapi.CopyCommands {
	if name == "" {
		name = "local"
	}
	commands := []settings.CopyCommand{}
	for _, command := range conf.CopyCommandsOrDefault() {
		commands = append(commands, settings.CopyCommand{Name: command.Name, Command: command.Expand(settings.CopyValues{
			Address: "127.0.0.1:1087", NoProxy: []string{"localhost"}, PAC: conf.PAC,
		})})
	}
	return appapi.CopyCommands{Rule: name, Address: "127.0.0.1:1087", Commands: commands}
}

func (fake *fakeRuntime) Check(conf *settings.Settings) error {
	if err := settings.Validate(conf); err != nil {
		return err
	}
	return supervisor.Check(fake.dir, &conf.Config)
}

func (fake *fakeRuntime) Reload() error {
	fake.reloads++
	return fake.err
}

func (fake *fakeRuntime) Status() appapi.Status {
	return fake.status
}

func (fake *fakeRuntime) Defaults() api.Defaults {
	return api.Defaults{
		UDP:    config.UDP{Idle: 60},
		TUN:    config.TUN{Name: "jumpway", Addresses: []string{"198.18.0.1/30"}, MTU: 1500},
		TPROXY: config.TPROXY{Backend: "iptables"},
		FakeIP: config.FakeIP{Ranges: boredconfig.Default().DNS.FakeIP.Ranges},
	}
}

// fakeSource stands in for the metrics registry behind the stats and processes services.
type fakeSource struct {
	snapshot      traffic.Snapshot
	summary       traffic.Summary
	resets        int
	disconnected  []uint64
	disconnectErr error
}

func (fake *fakeSource) Snapshot() traffic.Snapshot {
	return fake.snapshot
}

func (fake *fakeSource) Summary() traffic.Summary {
	return fake.summary
}

func (fake *fakeSource) LiveClients() []traffic.LiveClient {
	return nil
}

func (fake *fakeSource) TUNAddresses() []netip.Addr {
	return nil
}

func (fake *fakeSource) Hosts(addrs []netip.Addr) []string { return make([]string, len(addrs)) }

// fakeProcess is a runtime in this process.
type fakeProcess struct{}

func (fakeProcess) PID() int { return os.Getpid() }

func (fakeProcess) Listening() []netip.AddrPort { return nil }

func (fake *fakeSource) Since() time.Time {
	return time.Time{}
}

func (fake *fakeSource) Reset() {
	fake.resets++
}

func (fake *fakeSource) Disconnect(id uint64) error {
	fake.disconnected = append(fake.disconnected, id)
	return fake.disconnectErr
}

// fakePrivileged is a privileged service that is not installed.
type fakePrivileged struct{}

func (*fakePrivileged) Status() privileged.State      { return privileged.State{Supported: true} }
func (*fakePrivileged) Install(context.Context) error { return nil }
func (*fakePrivileged) Remove(context.Context) error  { return nil }

// fakeProber stands in for the probes of the runtime: it offers a rule and a node, and refuses to dial.
type fakeProber struct{}

func (*fakeProber) ProbeVias() api.ProbeVias {
	return api.ProbeVias{Rules: []string{"office"}, Nodes: []string{"hk"}}
}

func (*fakeProber) ProbeTransport(_ context.Context, via api.ProbeVia) (http.RoundTripper, error) {
	return nil, fmt.Errorf("%s: probes are off in tests", via)
}

func (*fakeProber) ProbePacket(_ context.Context, via api.ProbeVia) (net.PacketConn, error) {
	return nil, fmt.Errorf("%s: probes are off in tests", via)
}
