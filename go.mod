module github.com/wzshiming/jumpway

go 1.27.3

require (
	github.com/Xuanwo/go-locale v1.1.0
	github.com/atotto/clipboard v0.1.4
	github.com/go-webgpu/goffi v0.6.3
	github.com/gogpu/systray v0.3.0
	github.com/gorilla/handlers v1.5.2
	github.com/gorilla/mux v1.8.1
	github.com/kardianos/service v1.3.0
	github.com/pkg/browser v0.0.0-20210911075715-681adbf594b8
	github.com/prometheus/client_model v0.6.2
	github.com/prometheus/common v0.70.1
	// Pinned: later releases pull in ebitengine/purego on darwin, whose fakecgo
	// clashes with goffi's (duplicated _cgo_init), breaking the macOS link.
	github.com/shirou/gopsutil/v4 v4.24.8
	github.com/wzshiming/bored v0.0.0-20261227145614-c18840779c27
	github.com/wzshiming/bridge v0.15.1-0.20261224141649-fd7d82d9e751
	github.com/wzshiming/elevate v0.0.0-20261223100849-237f294cfa51
	github.com/wzshiming/netflow v0.0.0-20261225062448-d0ccceb1771e
	github.com/wzshiming/netflow/netset v0.0.0-20261215140056-bbbfe9f1d8b6
	github.com/wzshiming/notify v0.1.1
	github.com/wzshiming/openapiui/v2 v2.0.0
	github.com/wzshiming/permuteproxy v0.0.8-0.20261226083738-9a85dbe122b9
	github.com/wzshiming/sshd v0.5.1-0.20261226082301-b5b88668b3e6
	github.com/wzshiming/sysnotify v0.0.2
	github.com/wzshiming/sysproxy v0.3.0
	github.com/wzshiming/systheme v0.0.1
	github.com/wzshiming/tproxy v0.0.0-20261224143923-f0694e7f1a72
	github.com/wzshiming/tun v0.0.0-20261226131749-befbb50d03bf
	golang.org/x/crypto v0.61.0
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/aead/chacha20 v0.0.0-20180709150244-8b13a72661da // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/edsrzf/mmap-go v1.2.0 // indirect
	github.com/felixge/httpsnoop v1.0.4 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/google/btree v1.1.2 // indirect
	github.com/google/shlex v0.0.0-20191202100458-e7afc7fbc510 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/klauspost/cpuid/v2 v2.4.2 // indirect
	github.com/kr/text v0.1.0 // indirect
	github.com/lufia/plan9stats v0.0.0-20211012122336-39d0f177ccd0 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/pierrec/lz4/v4 v4.1.35 // indirect
	github.com/power-devops/perfstat v0.0.0-20260916203055-22a1a467d9f0 // indirect
	github.com/prometheus/client_golang v1.24.1 // indirect
	github.com/prometheus/procfs v0.21.1 // indirect
	github.com/shoenig/go-m1cpu v0.1.6 // indirect
	github.com/tklauser/go-sysconf v0.4.0 // indirect
	github.com/tklauser/numcpus v0.12.0 // indirect
	github.com/wzshiming/anyproxy v0.10.1-0.20261226090534-ebd44c0d56a5 // indirect
	github.com/wzshiming/bsbf v0.0.0-20261214085723-64290e412c34 // indirect
	github.com/wzshiming/cmux v0.6.0 // indirect
	github.com/wzshiming/hostmatcher v0.0.4 // indirect
	github.com/wzshiming/httpproxy v0.7.2-0.20261226082527-17fa16a13296 // indirect
	github.com/wzshiming/httpseek v0.8.0 // indirect
	github.com/wzshiming/iplocation v0.3.0 // indirect
	github.com/wzshiming/netflow/defaultroute v0.0.0-20261215140056-bbbfe9f1d8b6 // indirect
	github.com/wzshiming/shadowsocks v0.6.1-0.20261226082319-230d3afb70be // indirect
	github.com/wzshiming/sni v0.0.10 // indirect
	github.com/wzshiming/socks4 v0.6.1-0.20261226082505-eb87f67e7147 // indirect
	github.com/wzshiming/socks5 v0.10.1-0.20261226082441-aae96d215e2d // indirect
	github.com/wzshiming/sshproxy v0.9.0 // indirect
	github.com/wzshiming/trie v0.4.0 // indirect
	github.com/wzshiming/windivert v0.0.0-20261209073724-555dcabf92a6 // indirect
	github.com/wzshiming/wintun v0.0.0-20261106175824-f7950ee936b8 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	golang.org/x/exp v0.0.0-20250711185948-6ae5c78190dc // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	golang.zx2c4.com/wintun v0.0.0-20230126152724-0fa3db229ce2 // indirect
	golang.zx2c4.com/wireguard v0.0.0-20261024220952-b3bc704ef0ee // indirect
	golang.zx2c4.com/wireguard/windows v1.1.1 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
	gvisor.dev/gvisor v0.0.0-20261029062900-94fcb330700e // indirect
	lukechampine.com/blake3 v1.5.3 // indirect
)
