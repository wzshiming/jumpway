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
	'compatibility.tailscale': 'Tailscale',
	'compatibility.tailscale.help':
		"Pass Tailscale's networks, 100.64.0.0/10 and fd7a:115c:a1e0::/48 (the set @tailscale), in the default TUN rules, and have the UDP that Tailscale sends to its peers from its usual port, 41641, leave from this machine instead of going through the rule's way, whatever the rules of TUN and TPROXY say, so that Tailscale keeps working."
};
