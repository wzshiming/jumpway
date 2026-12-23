package plugin

// TailscaleNetworks are the blocks Tailscale and other overlay networks put their hosts in: the shared address space
// 100.64.0.0/10, where MagicDNS answers at 100.100.100.100, and the IPv6 block of Tailscale, fd7a:115c:a1e0::/48.
var TailscaleNetworks = []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}

// Tailscale lets Tailscale and other overlay networks run beside the captures. It is off by default: the config's
// compatibility turns it on with tailscale: true. Then:
//   - The TUN lets the set tailscale, TailscaleNetworks, through by its default rules, which keeps them out of its
//     routes: their own interfaces route them, so that the connections of this machine, JumpWay's to a hop or to MagicDNS
//     included, reach those hosts through them. The default rules of both entries already let the reserved blocks,
//     which hold TailscaleNetworks, through.
//   - Both entries let the UDP that is sent from the port of Tailscale, 41641, through, which package translate
//     puts before all of their rules, those of the settings or the default ones.
//
// The rules of the TPROXY capture name the set as @tailscale.
var Tailscale = Plugin{
	Name:     "tailscale",
	Sets:     map[string][]string{"tailscale": TailscaleNetworks},
	TUNRules: []string{"pass->@tailscale"},
}
