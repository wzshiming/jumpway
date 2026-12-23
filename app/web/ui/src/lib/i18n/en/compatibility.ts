// Settings: the Compatibility section, whose options let TUN and TPROXY coexist with other programs.
export const compatibility = {
	'settingsSection.compatibility': 'Compatibility',
	compatibilityIntro:
		"Options that let TUN and TPROXY coexist with another program that shapes this machine's network, such as a VPN. An option turned on puts its rules first in the default rules of TUN and TPROXY, adds its sets for the rules to name, and may let the UDP of its VPN tunnels leave the capture rather than go through the rule's way.",
	compatibilityOptions: 'Compatibility options',
	compatibilityNone: 'This build of JumpWay has no compatibility option.',
	compatibilityDefaultOn: 'On by default',
	compatibilityDefaultOff: 'Off by default',
	compatibilityTUNRules: 'First in the default TUN rules: {rules}',
	compatibilityTPROXYRules: 'First in the default TPROXY rules: {rules}',
	compatibilitySets: 'Sets: {sets}',
	compatibilityTunnel: 'Its VPN tunnels leave the capture.',
	'compatibility.tailscale': 'Tailscale',
	'compatibility.tailscale.help':
		"Pass Tailscale's networks, 100.64.0.0/10 and fd7a:115c:a1e0::/48 (the set @tailscale), whatever the TUN rules say, and have the WireGuard and disco UDP that Tailscale sends to its peers leave from this machine instead of going through the rule's way, so that Tailscale keeps working while TUN or TPROXY is on."
};
