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
	github.com/prometheus/client_golang v1.24.1
	// Pinned: later releases pull in ebitengine/purego on darwin, whose fakecgo
	// clashes with goffi's (duplicated _cgo_init), breaking the macOS link.
	github.com/shirou/gopsutil/v4 v4.24.8
	github.com/wzshiming/anyproxy v0.10.0
	github.com/wzshiming/bridge v0.15.1-0.20261216133732-c3acca3c7a1b
	github.com/wzshiming/cmux v0.6.0
	github.com/wzshiming/elevate v0.0.0-20261215104939-4b2580eafc34
	github.com/wzshiming/hostmatcher v0.0.4-0.20261216133530-8b619418ccfd
	github.com/wzshiming/httpcache v0.4.0
	github.com/wzshiming/httpproxy v0.7.1
	github.com/wzshiming/iplocation v0.3.0
	github.com/wzshiming/netflow v0.0.0-20261216133449-76609b8fa951
	github.com/wzshiming/netflow/netset v0.0.0-20261215140056-bbbfe9f1d8b6
	github.com/wzshiming/notify v0.1.1
	github.com/wzshiming/openapiui/v2 v2.0.0
	github.com/wzshiming/permuteproxy v0.0.7
	github.com/wzshiming/shadowsocks v0.6.0
	github.com/wzshiming/socks4 v0.6.0
	github.com/wzshiming/socks5 v0.10.0
	github.com/wzshiming/sshd v0.5.0
	github.com/wzshiming/sshproxy v0.9.0
	github.com/wzshiming/sysnotify v0.0.2
	github.com/wzshiming/sysproxy v0.2.2
	github.com/wzshiming/systheme v0.0.1
	github.com/wzshiming/tproxy v0.0.0-20261215144109-65c82e8db75a
	github.com/wzshiming/tun v0.0.0-20261216134508-f0f18399f592
	golang.org/x/crypto v0.61.0
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
	golang.zx2c4.com/wireguard v0.0.0-20261024220952-b3bc704ef0ee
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
	github.com/kr/pretty v0.1.0 // indirect
	github.com/kylelemons/godebug v1.1.0 // indirect
	github.com/lufia/plan9stats v0.0.0-20211012122336-39d0f177ccd0 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/pierrec/lz4/v4 v4.1.35 // indirect
	github.com/power-devops/perfstat v0.0.0-20260916203055-22a1a467d9f0 // indirect
	github.com/prometheus/client_model v0.6.2 // indirect
	github.com/prometheus/common v0.70.1 // indirect
	github.com/prometheus/procfs v0.21.1 // indirect
	github.com/shoenig/go-m1cpu v0.1.6 // indirect
	github.com/tklauser/go-sysconf v0.4.0 // indirect
	github.com/tklauser/numcpus v0.12.0 // indirect
	github.com/wzshiming/bsbf v0.0.0-20261214085723-64290e412c34 // indirect
	github.com/wzshiming/httpseek v0.8.0 // indirect
	github.com/wzshiming/netflow/defaultroute v0.0.0-20261215140056-bbbfe9f1d8b6 // indirect
	github.com/wzshiming/sni v0.0.10 // indirect
	github.com/wzshiming/trie v0.4.0 // indirect
	github.com/wzshiming/windivert v0.0.0-20261209073724-555dcabf92a6 // indirect
	github.com/wzshiming/wintun v0.0.0-20261106175824-f7950ee936b8 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	golang.org/x/exp v0.0.0-20250711185948-6ae5c78190dc // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	golang.zx2c4.com/wintun v0.0.0-20230126152724-0fa3db229ce2 // indirect
	golang.zx2c4.com/wireguard/windows v1.1.1 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
	gopkg.in/check.v1 v1.0.0-20180628173108-788fd7840127 // indirect
	gvisor.dev/gvisor v0.0.0-20261029062900-94fcb330700e // indirect
	lukechampine.com/blake3 v1.5.3 // indirect
)
