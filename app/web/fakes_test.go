package web

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/privileged"
)

// fakeRuntime stands in for the engine: it counts reloads and records what it was asked to explain and select.
type fakeRuntime struct {
	reloads int
	err     error
	status  api.Status
	// explained are the settings ExplainTUN and ExplainTPROXY were asked about.
	explained []any
	// selected are the selections SelectMode, SelectLanguage and SetStartup were asked for, as "mode=rule",
	// "language=code" and "startup=enabled".
	selected []string
	// selectErr is what SelectMode, SelectLanguage and SetStartup return.
	selectErr error
	// lists is what Lists returns, and refreshed the lists RefreshList was asked for.
	lists     []lists.Status
	refreshed []string
	// hostsFiles is what HostsFiles returns, and refreshedHosts the DNS RefreshHostsFiles was asked for.
	hostsFiles     []lists.Status
	refreshedHosts []string
}

func (fake *fakeRuntime) HostsFiles() []lists.Status { return fake.hostsFiles }

func (fake *fakeRuntime) RefreshHostsFiles(name string) error {
	if !slices.ContainsFunc(fake.hostsFiles, func(status lists.Status) bool { return status.Name == name }) {
		return fmt.Errorf("DNS %q has no hosts files", name)
	}
	fake.refreshedHosts = append(fake.refreshedHosts, name)
	return nil
}

func (fake *fakeRuntime) Lists() []lists.Status { return fake.lists }

func (fake *fakeRuntime) TraceRoute(_ context.Context, routes []config.Route, network, address, protocol string) (api.RouteTrace, error) {
	if address == "" {
		return api.RouteTrace{}, fmt.Errorf("address is empty")
	}
	return api.RouteTrace{Path: []int{len(routes) - 1}, Network: network, Protocol: protocol, Domain: address, Port: 443}, nil
}

func (fake *fakeRuntime) RefreshList(name string) error {
	if !slices.ContainsFunc(fake.lists, func(status lists.Status) bool { return status.Name == name }) {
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

func (fake *fakeRuntime) CopyCommands(settings config.SystemProxy, name string) api.CopyCommands {
	if name == "" {
		name = "local"
	}
	commands := []config.CopyCommand{}
	for _, command := range settings.CopyCommandsOrDefault() {
		commands = append(commands, config.CopyCommand{Name: command.Name, Command: command.Expand(config.CopyValues{
			Address: "127.0.0.1:1087", NoProxy: []string{"localhost"}, PAC: settings.PAC,
		})})
	}
	return api.CopyCommands{Rule: name, Address: "127.0.0.1:1087", Commands: commands}
}

func (fake *fakeRuntime) Reload() error {
	fake.reloads++
	return fake.err
}

func (fake *fakeRuntime) Status() api.Status {
	return fake.status
}

func (fake *fakeRuntime) Defaults() api.Defaults {
	return api.Defaults{
		UDP:    config.UDP{Idle: config.DefaultUDPIdle},
		TUN:    config.TUN{Name: "jumpway", Addresses: []string{"198.18.0.1/30"}, MTU: 1500},
		TPROXY: config.TPROXY{Backend: config.TPROXYBackendIPTables},
		FakeIP: config.FakeIP{Ranges: config.DefaultFakeIPRanges},
	}
}

// fakeSource stands in for the metrics registry behind the stats and processes services.
type fakeSource struct {
	snapshot      metrics.Snapshot
	summary       metrics.Summary
	resets        int
	disconnected  []uint64
	disconnectErr error
}

func (fake *fakeSource) Snapshot() metrics.Snapshot {
	return fake.snapshot
}

func (fake *fakeSource) Summary() metrics.Summary {
	return fake.summary
}

func (fake *fakeSource) LiveClients() []metrics.LiveClient {
	return nil
}

func (fake *fakeSource) TUNAddresses() []netip.Addr {
	return nil
}

func (fake *fakeSource) Host(netip.Addr) string {
	return ""
}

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

// fakeGeo answers fixed locations, host names and database states.
type fakeGeo struct{}

func (fakeGeo) Settings() geoip.Settings {
	return geoip.Settings{CachePath: "/home/me/.jumpway/cache/iplocation"}
}

func (fakeGeo) LookupHost(host string) ([]netip.Addr, geoip.Status) {
	switch host {
	case "dns.google":
		return []netip.Addr{netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("8.8.8.8")}, geoip.StatusFound
	case "slow.example":
		return nil, geoip.StatusPending
	}
	return nil, geoip.StatusFailed
}

func (fakeGeo) LookupNames(addr netip.Addr) ([]string, geoip.Status) {
	if addr == netip.MustParseAddr("8.8.8.8") {
		return []string{"dns.google"}, geoip.StatusFound
	}
	if addr == netip.MustParseAddr("1.1.1.1") {
		return nil, geoip.StatusPending
	}
	return nil, geoip.StatusDisabled
}

func (fakeGeo) Database() geoip.DatabaseStatus {
	return geoip.DatabaseStatus{State: geoip.StateFailed, Error: "download: connection reset"}
}

func (fakeGeo) Lookup(addr netip.Addr) (geoip.Info, geoip.Status) {
	if !geoip.Public(addr) {
		return geoip.Info{}, geoip.StatusLocal
	}
	if addr == netip.MustParseAddr("203.0.113.9") {
		return geoip.Info{}, geoip.StatusFailed
	}
	return geoip.Info{Country: "US", ASN: 15169, Org: "Google LLC"}, geoip.StatusFound
}

// fakeProber stands in for the engine's probes: it offers a rule and a node, and refuses to dial.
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
