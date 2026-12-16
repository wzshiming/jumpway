# Architecture

This page is a map of the code: what each package does, how they depend on each other, and what happens from the start
of the program to a byte crossing a way. What JumpWay does for the user, and every config field, is in the
[README](README.md).

## Layout

```
cmd/jumpway/          the executable: picks what this run is, see "Start"
jumpway.go            the application's name, shared by the service, the log and the tray

app/                  the user interfaces, which drive the engine
  tray/               the system tray menu
  headless/           the engine and its web UI without a tray, as the OS service runs it
  web/                the web UI: HTTP handler, JSON API and the compiled front end
    services/         one package per API (configs, stats, processes, geo, authorization)
    route/, openapi/  generated from services by `make generate`
    ui/               the Svelte front end; `make ui` builds it into statics/
    statics/          the built front end, committed and embedded

engine/               the runtime, free of any user interface
  api/                what the runtime reports, and the interface the web API drives it through

config/               config.yaml: its model, validation, no_proxy list and the Store that reads and writes it
proxy/                a rule's network plumbing: dial through a way, serve proxy protocols, forward, relisten
tunproxy/             the TCP, UDP and DNS flows the TUN and TPROXY entries capture

metrics/              traffic counters per rule, hop, target and connection; Prometheus exposition
sockowner/            which local process owns a socket
geoip/                country and AS of an IP address

privileged/           what runs with administrator privileges, and how JumpWay gets them
daemon/               the OS service: install, remove, start, stop, run
keepalive/            have the OS service restart JumpWay after a failure, not after a Quit
watchdog/             end a process that hangs, so that the OS service starts it again

log/                  logs, desktop alerts and crash reports
i18n/                 the messages shown to the user, translated
icon/                 the tray icons

tools/                release build scripts and the pinned code generator
```

## Dependencies

The packages form layers. A package imports only from its own layer or the layers below it, never from above:

| Layer            | Packages                                                                                   |
|------------------|--------------------------------------------------------------------------------------------|
| entry            | `cmd/jumpway`                                                                              |
| user interfaces  | `app/tray`, `app/headless`, `app/web`, `app/web/services/*`, `app/web/route`               |
| runtime          | `engine`, `engine/api`                                                                     |
| building blocks  | `proxy`, `tunproxy`, `metrics`, `geoip`, `config`, `privileged`, `daemon`, `keepalive`, `watchdog` |
| foundation       | `log`, `i18n`, `sockowner`, `icon`, `jumpway`                                              |

- The web API depends on `engine/api`, not on `engine`, so it can be tested with a fake runtime.
- `engine` knows nothing of the tray or the web UI: it reports changes through `engine.Observer` and serves the
  `http.Handler` it is given.
- `proxy` and `tunproxy` know nothing of the config: `engine` turns a `config.Rule` into their arguments.

`layers_test.go` checks these layers: a new package goes into its table and into this one.

## Start

`cmd/jumpway` decides what this run of the executable is:

1. A subcommand that runs with administrator privileges (`tun-helper`, `tproxy-elevated`, `privileged-session`,
   `privileged-service`): `privileged.Dispatch` runs it and exits.
2. One argument (`install`, `start`, `stop`, `remove`, `status`): `daemon.Exec` manages the OS service.
3. No desktop, or `tray: false` in the config: `app/headless` runs the engine and its web UI under `daemon.Run`.
4. Otherwise `app/tray` runs the engine with the tray menu and the web UI.

Both front ends create an `engine.Engine`, give it the handler of `web.NewRuntimeHandler`, start `watchdog.Run` with
the engine's probes, and call `Start`.

## The engine

Every change of the engine runs on its actions worker, one at a time (`Engine.do`): a reload, the selection of the
system proxy, of the TUN or of the TPROXY entry. The files of the package follow its parts:

| File                         | What                                                                                     |
|------------------------------|------------------------------------------------------------------------------------------|
| `engine.go`                  | the `Engine` and its lifecycle (`Init`, `Start`, `Stop`)                                 |
| `worker.go`                  | the actions worker, and the actions queued on it (`Reload`, `SelectTUN`, ...)            |
| `status.go`                  | report the state: `Engine.Status`, `Engine.Snapshot`, and the `Observer` calls           |
| `reload.go`                  | apply the stored config: restart the rules that changed, keep the rest running           |
| `rule.go`                    | start one rule: build its listener, its dialer and serve it                              |
| `snapshot.go`                | `Rule`, the state of an enabled rule, and `Snapshot`, the state a user interface shows   |
| `base.go`                    | the first hop of every rule: the networks of this machine, direct UDP                    |
| `udp.go`, `virtual.go`       | a rule's UDP policy and its in-process (virtual) listeners                               |
| `system_proxy.go`            | point the system proxy at a rule                                                         |
| `tun.go`, `tproxy.go`        | run the TUN and the TPROXY capture through a rule                                        |
| `capture*.go`                | what the TUN and TPROXY entries share: their selection, serving, flows and DNS           |
| `live.go`, `explain.go`      | update a running capture in place; explain how a capture would split traffic             |
| `geo.go`                     | configure the IP location databases and the way they download through                    |
| `webui.go`, `recover.go`     | the web UI's state and listener; start failed parts again with back-off                  |
| `delayed_start.go`           | put the start off after failed runs in a row (`StartAfterFailures`)                      |
| `probes.go`                  | the checks the watchdog runs                                                             |

A reload fingerprints every enabled rule: a rule whose fingerprint did not change keeps running, untouched.

## A rule

A rule listens, and sends what it accepts through its way (`engine/rule.go`):

```
client ──► listener ──► proxy.RunProxy / proxy.RunForward ──► dialer ──► hop ──► hop ──► target
           (local, remote                                     (proxy.NewChainDialer
            or virtual)                                         + retries, no_proxy, metrics)
```

- **Listener.** On this machine, at the far side of the listen way (`proxy.NewListenConfig`), or an in-process channel
  (virtual). `proxy.Serve` listens again with back-off whenever the listener fails.
- **Serving.** `proxy.RunProxy` serves every protocol of the rule on one port and tells them apart by their first
  bytes; `proxy.RunForward` pipes every connection to a fixed target.
- **Dialer.** `proxy.NewChainDialer` chains the hops of the forward way, each node balancing its URLs;
  `proxy.NewRetryDialer` retries, the no_proxy list sends some targets directly, and `metrics` wraps every hop and
  the rule itself to count the traffic.

The client's address travels in the dial's context (`proxy.WithClientAddr`), so that `metrics` attributes each
connection to the process that opened it (`sockowner`).

## The TUN and TPROXY entries

Selecting a rule for the TUN or the TPROXY entry captures this machine's traffic and sends it through that rule's
dialer. Opening a TUN or installing packet filter rules takes administrator privileges, so JumpWay starts a helper
through `privileged` (a privileged service installed once, or a session behind one prompt). The helper hands the
captured flows back, and `tunproxy` serves them: TCP and UDP through the rule's way, DNS through the servers and way of
the `dns` section. While a capture runs, the engine's own sockets bypass it, and a reload changes its routes and rules in
place (`engine/live.go`) instead of reopening it.

## Development

```bash
make test        # go test ./... with the race detector
make vet         # go vet, the e2e tests included
make generate    # regenerate app/web/route and app/web/openapi from the services
make ui          # build the front end into app/web/statics
make ui-check    # type-check and unit-test the front end
make release     # build the release of this OS into release/
```

The end-to-end tests of the captures need administrator privileges; CI runs them (`.github/workflows/ci.yml`).
After changing a service in `app/web/services`, run `make generate`. After changing `app/web/ui`, run `make ui` and
commit `app/web/statics`: CI checks that it matches the sources.
