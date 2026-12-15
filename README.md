# Jump Way

A cross-platform proxy GUI client

[![Build Darwin](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_darwin.yml)
[![Build Windows](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_windows.yml)
[![Build Linux](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml/badge.svg)](https://github.com/wzshiming/jumpway/actions/workflows/build_linux.yml)

## Features

- System tray with system proxy, power on, and proxy export lines for shells
- TUN and TPROXY entries to route this machine's traffic through a rule
- Web UI to configure rules and view traffic statistics
- Multi-level proxy via [Bridge](https://github.com/wzshiming/bridge) and [Permute Proxy](https://github.com/wzshiming/permuteproxy)
- Multiple proxy protocols on one port via [Any Proxy](https://github.com/wzshiming/anyproxy): HTTP, SOCKS4, SOCKS5, SSH, Shadowsocks
- SOCKS5 UDP support
- Port forwarding and remote entry over SSH
- Traffic statistics with Prometheus metrics
- IP location of peers and targets via [IP Location](https://github.com/wzshiming/iplocation)
- Headless mode and OS service (`jumpway install|start|stop|remove|status`)
- I18n

## License

Licensed under the MIT License. See [LICENSE](https://github.com/wzshiming/jumpway/blob/master/LICENSE) for the full license text.
