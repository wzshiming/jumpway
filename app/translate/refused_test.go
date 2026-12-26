package translate

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/settings/config"
)

// check is why the settings of text are not saved, as package supervisor has it: they are refused themselves, or what is
// made of them is.
func check(t *testing.T, text string) error {
	t.Helper()
	conf := &config.Config{}
	if err := yaml.Unmarshal([]byte(text), conf); err != nil {
		t.Fatal(err)
	}
	if err := config.Validate(conf); err != nil {
		t.Fatalf("the settings are refused before they are translated: %v", err)
	}
	out, names, err := Config(conf, Options{ConfigDir: "/etc/jumpway", Home: "/home/me"})
	if err != nil {
		return err
	}
	if err := bored.Validate(out); err != nil {
		return errors.New(names.Error(err.Error()))
	}
	return nil
}

// foreign are the names of the runtime's configuration that the settings do not have.
var foreign = regexp.MustCompile(`\b(ways|proxies|forwards|resolvers?|hops|urls|(forward|listen)_way|geoip\.download|download\.\w+)\b|(^|[^.])\bservers\[|one of servers`)

// TestRefused has what the settings leave to the runtime refused once it is translated, by a message that starts with
// the field of the settings and has none of the runtime's.
func TestRefused(t *testing.T) {
	for _, test := range []struct{ name, text, want string }{
		// Of the rules.
		{"password_without_username", `rules: [{name: a, listen: {password: secret}}]`, `rules[0].listen.password is set but username is empty`},
		{"username_with_colon", `rules: [{name: a, listen: {username: "us:er", password: secret}}]`, `rules[0].listen.username "us:er" must not contain ":"`},
		{"cipher_without_password", `rules: [{name: a, listen: {cipher: aes-256-gcm}}]`, `rules[0].listen.cipher is set but password is empty`},
		{"cipher_with_username_without_password", `rules: [{name: a, listen: {username: user, cipher: aes-256-gcm}}]`, `rules[0].listen.cipher is set but password is empty`},
		{"unsupported_cipher", `rules: [{name: a, listen: {password: secret, cipher: rot13}}]`, `rules[0].listen.cipher "rot13" is unsupported`},
		{"unknown_protocol", `rules: [{name: a, listen: {protocols: [{type: http}, {type: quic}]}}]`, `rules[0].listen.protocols[1].type "quic" is unknown`},
		{"empty_protocol_type", `rules: [{name: a, listen: {protocols: [{type: "", username: alice}]}}]`, `rules[0].listen.protocols[0].type "" is unknown`},
		{"duplicate_protocol", `rules: [{name: a, listen: {protocols: [{type: http}, {type: socks5}, {type: http}]}}]`, `rules[0].listen.protocols[2].type "http" is duplicated`},
		{"protocol_username_with_colon", `rules: [{name: a, listen: {protocols: [{type: http, username: "a:b", password: secret}]}}]`, `rules[0].listen.protocols[0].username "a:b" must not contain ":"`},
		{"protocol_cipher_on_http", `rules: [{name: a, listen: {protocols: [{type: http, cipher: aes-256-gcm}]}}]`, `rules[0].listen.protocols[0].cipher is only used by ss`},
		{"protocol_unsupported_cipher", `rules: [{name: a, listen: {protocols: [{type: ss, password: secret, cipher: rot13}]}}]`, `rules[0].listen.protocols[0].cipher "rot13" is unsupported`},
		{"ss_without_cipher", `rules: [{name: a, listen: {protocols: [{type: ss, password: secret}]}}]`, `rules[0].listen.protocols[0].cipher is empty`},
		{"ss_without_password", `rules: [{name: a, listen: {username: user, protocols: [{type: http}, {type: ss, cipher: aes-256-gcm}]}}]`, `rules[0].listen.protocols[1].cipher is set but password is empty`},
		{"ss_inherits_cipher_without_password", `rules: [{name: a, listen: {cipher: aes-256-gcm, protocols: [{type: ss}]}}]`, `rules[0].listen.cipher is set but password is empty`},
		{"protocol_password_without_username", `rules: [{name: a, listen: {protocols: [{type: http, password: secret}]}}]`, `rules[0].listen.protocols[0].password is set but username is empty`},
		{"protocol_password_without_username_beside_ss", `rules: [{name: a, listen: {password: shared, protocols: [{type: ss, cipher: aes-256-gcm}, {type: socks5, password: secret}]}}]`, `rules[0].listen.protocols[1].password is set but username is empty`},
		{"shared_password_without_ss", `rules: [{name: a, listen: {password: secret, protocols: [{type: http}]}}]`, `rules[0].listen.password is set but username is empty`},
		{"shared_password_unused_by_ss", `rules: [{name: a, listen: {password: secret, protocols: [{type: http}, {type: ss, password: other, cipher: aes-256-gcm}]}}]`, `rules[0].listen.password is set but username is empty`},
		{"cipher_without_ss_selected", `rules: [{name: a, listen: {password: secret, cipher: aes-256-gcm, protocols: [{type: http}]}}]`, `rules[0].listen.cipher is set but protocols has no ss`},
		{"tun_protocol_is_unknown", `rules: [{name: a, listen: {protocols: [{type: tun}]}}]`, `rules[0].listen.protocols[0].type "tun" is unknown`},
		{"tun_protocol_beside_http_is_unknown", `rules: [{name: a, listen: {protocols: [{type: http}, {type: tun}]}}]`, `rules[0].listen.protocols[1].type "tun" is unknown`},
		{"no_lb", `rules: [{name: a, forward: {way: [{lb: []}]}}]`, `rules[0].forward.way[0] has no proxy URL and names no node`},
		{"empty_lb", `rules: [{name: a, forward: {way: [{lb: [""]}]}}]`, `rules[0].forward.way[0] has an empty proxy URL`},
		{"whitespace_lb", `rules: [{name: a, forward: {way: [{lb: [" \t\n"]}]}}]`, `rules[0].forward.way[0] has an empty proxy URL`},
		{"invalid_url", `rules: [{name: a, forward: {way: [{lb: ["socks5://[::1"]}]}}]`, `rules[0].forward.way[0]: invalid proxy URL "socks5://[::1"`},
		{"ip_without_scheme", `rules: [{name: a, forward: {way: [{lb: ["127.0.0.1:1080"]}]}}]`, `rules[0].forward.way[0]: invalid proxy URL "127.0.0.1:1080"`},
		{"no_scheme", `rules: [{name: a, forward: {way: [{lb: ["/just/a/path"]}]}}]`, `rules[0].forward.way[0]: "/just/a/path" is neither a proxy URL`},
		{"forward_way_no_scheme", `rules: [{name: a, forward: {way: [{lb: [x]}]}}]`, `rules[0].forward.way[0]: "x" is neither a proxy URL`},
		{"remote_listen_no_lb", `rules: [{name: a, listen: {way: [{lb: []}]}}]`, `rules[0].listen.way[0] has no proxy URL and names no node`},
		{"remote_listen_empty_lb", `rules: [{name: a, listen: {way: [{lb: [""]}]}}]`, `rules[0].listen.way[0] has an empty proxy URL`},
		{"remote_listen_invalid_url", `rules: [{name: a}, {name: b, listen: {way: [{lb: ["ssh://[::1"]}]}}]`, `rules[1].listen.way[0]: invalid proxy URL "ssh://[::1"`},
		{"remote_listen_no_scheme", `rules: [{name: a, listen: {way: [{lb: ["/just/a/path"]}]}}]`, `rules[0].listen.way[0]: "/just/a/path" is neither a proxy URL`},
		{"second_node_error", `rules: [{name: a, forward: {way: [{lb: ["socks5://a:1080"]}, {lb: []}]}}]`, `rules[0].forward.way[1] has no proxy URL and names no node`},
		{"second_lb_error", `rules: [{name: a, forward: {way: [{lb: ["socks5://a:1080", ""]}]}}]`, `rules[0].forward.way[0] has an empty proxy URL`},
		{"disabled_rule_url_error", `rules: [{name: a}, {name: b, disabled: true, forward: {way: [{lb: []}]}}]`, `rules[1].forward.way[0] has no proxy URL and names no node`},
		{"duplicate_local_address", `rules: [{name: a, listen: {host: 127.0.0.1, port: 9000}}, {name: b, listen: {port: 9000}}]`, `rules[1].listen 127.0.0.1:9000 is already used by rules[0]`},
		{"ipv6_collision", `rules: [{name: a, listen: {host: "::1", port: 9000}}, {name: b, listen: {host: "::1", port: 9000}}]`, `rules[1].listen [::1]:9000 is already used by rules[0]`},
		{"duplicate_virtual_listen", `rules: [{name: a, listen: {virtual: x}}, {name: b, listen: {virtual: x}}]`, `rules[1].listen virtual://x is already used by rules[0]`},
		{"unknown_udp_mode", `udp: {mode: x}`, `udp.mode "x" is unknown`},
		{"unknown_udp_nat", `udp: {nat: cone}`, `udp.nat "cone" is unknown`},
		// Of the nodes.
		{"node_unknown_entry", `nodes: [{name: g, entries: [x]}]`, `nodes[0].entries[0]: "x" is neither a proxy URL`},
		{"node_loop", `nodes: [{name: g, entries: [h]}, {name: h, entries: ["socks5://a:1", g]}]`, `nodes[0].entries lead back round a loop of nodes: g → h → g`},
		{"node_bad_url", `nodes: [{name: a, entries: ["%:x"]}]`, `nodes[0].entries[0]: invalid proxy URL "%:x"`},
		{"node_self", `nodes: [{name: g, entries: [g]}]`, `nodes[0].entries lead back round a loop of nodes: g → g`},
		{"unknown_node", `rules: [{name: a, listen: {port: 1087}, forward: {way: [{lb: [hk]}]}}]`, `rules[0].forward.way[0]: "hk" is neither a proxy URL`},
		// Of the routes and the lists.
		{"action_with_way", `rules: [{name: auto, forward: {routes: [{action: direct}, {way: [{lb: ["socks5://jp.example:1080"]}], action: direct}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[1].action "direct" ends the path: it takes no way and no routes`},
		{"action_with_routes", `rules: [{name: auto, forward: {routes: [{routes: [{action: direct}], action: reject}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].action "reject" ends the path`},
		{"rule_with_action", `rules: [{name: auto, forward: {routes: [{action: direct, rule: auto}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].rule "auto" ends the path`},
		{"rule_with_way", `rules: [{name: auto, forward: {routes: [{way: [{lb: ["socks5://jp.example:1080"]}], rule: auto}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].rule "auto" ends the path: it takes no way, no routes and no action`},
		{"rule_itself", `rules: [{name: auto, forward: {routes: [{rule: auto}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes lead back round a loop of rules: auto → auto`},
		{"rule_loop", `rules: [{name: a, forward: {routes: [{rule: b}]}}, {name: b, forward: {routes: [{way: [{lb: ["socks5://jp.example:1080"]}], routes: [{rule: a}]}]}}]`, `rules[0].forward.routes lead back round a loop of rules: a → b → a`},
		{"unknown_action", `rules: [{name: auto, forward: {routes: [{action: drop}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].action "drop" is unknown`},
		{"way_of_a_route", `rules: [{name: auto, forward: {routes: [{way: [{lb: ["socks5://jp.example:1080"]}]}, {way: [{lb: []}]}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[1].way[0] has no proxy URL and names no node`},
		{"routes_of_a_route", `rules: [{name: auto, forward: {routes: [{way: [{lb: ["socks5://jp.example:1080"]}], routes: [{way: [{lb: ["socks5://jp.example:1080"]}]}, {match: {geoip: []}}]}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].routes[1].match.geoip has no values`},
		{"list_of_a_route_of_a_route", `rules: [{name: auto, forward: {routes: [{routes: [{routes: [{match: {list: [cn]}}]}]}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].routes[0].routes[0].match.list "cn" is not one of lists`},
		{"unknown_kind", `rules: [{name: auto, forward: {routes: [{action: direct}, {match: {colour: [red]}, action: direct}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[1].match.colour is not a kind of condition`},
		{"kind_without_values", `rules: [{name: auto, forward: {routes: [{match: {port: []}, action: direct}]}}, {name: fixed, forward: {host: example.com, port: 22}}]`, `rules[0].forward.routes[0].match.port has no values`},
		{"list_not_defined", `rules: [{name: auto, forward: {routes: [{match: {list: [ads, cn]}, action: direct}]}}, {name: fixed, forward: {host: example.com, port: 22}}], lists: [{name: ads, entries: [ads.example]}]`, `rules[0].forward.routes[0].match.list "cn" is not one of lists`},
		{"list_name", `lists: [{name: "My List", entries: [example.com]}]`, `lists[0].name: the name "My List" is not made of lower-case letters`},
		{"list_name_empty", `lists: [{name: "", entries: [example.com]}]`, `lists[0].name: the name "" is not made of`},
		{"list_name_upper_case", `lists: [{name: "Ads", entries: [example.com]}]`, `lists[0].name: the name "Ads" is not made of`},
		{"list_name_leading_dash", `lists: [{name: "-ads", entries: [example.com]}]`, `lists[0].name: the name "-ads" is not made of`},
		{"list_name_with_space", `lists: [{name: "my list", entries: [example.com]}]`, `lists[0].name: the name "my list" is not made of`},
		{"list_name_not_ascii", `lists: [{name: "广告", entries: [example.com]}]`, `lists[0].name: the name "广告" is not made of`},
		{"list_name_taken", `lists: [{name: ads, entries: [a.example]}, {name: ads, entries: [b.example]}]`, `lists[1].name: the name "ads" is given twice`},
		{"list_without_source", `lists: [{name: ads}]`, `lists[0]: has neither entries nor sources`},
		{"list_file_and_url", `lists: [{name: ads, sources: [{file: a.txt, url: "https://example.com/a.txt"}]}]`, `lists[0]: sources[0] file and url cannot both be set`},
		{"list_interval", `lists: [{name: ads, sources: [{url: "https://example.com/a.txt", update_interval: daily}]}]`, `lists[0].sources[0].update_interval "daily" is not a duration such as "24h"`},
		{"list_interval_too_short", `lists: [{name: ads, sources: [{url: "https://example.com/a.txt", update_interval: "5m"}]}]`, `lists[0]: sources[0] update_interval 5m0s is shorter than 1h0m0s`},
		{"list_format", `lists: [{name: ads, sources: [{file: a.dat, format: dat}]}]`, `lists[0]: sources[0] format "dat" is not a format`},
		{"list_option_unknown", `lists: [{name: ads, sources: [{file: a.txt, options: {nope: [cn]}}]}]`, `lists[0]: sources[0] format auto: option "nope" is unknown`},
		{"list_option_of_its_format", `lists: [{name: cn, sources: [{file: geo.dat, format: geosite, options: {tags: [cn]}}]}]`, `lists[0]: sources[0] format geosite: option "tags" is unknown`},
		{"ip_location_unknown_country_source", `ip_location: {country_source: nope}`, `ip_location: unknown country source "nope"`},
		{"ip_location_unknown_asn_source", `ip_location: {asn_source: nope}`, `ip_location: unknown ASN source "nope"`},
		{"ip_location_bad_interval", `ip_location: {update_interval: daily}`, `ip_location.update_interval "daily" is not a duration such as "24h"`},
		{"ip_location_short_interval", `ip_location: {update_interval: 5m}`, `ip_location.update_interval 5m0s is shorter than 1h0m0s`},
		{"list_download_rule_without_url", `rules: [{name: gate, listen: {port: 1}}], lists: [{name: ads, sources: [{file: a.txt, download_rule: gate}]}]`, `lists[0]: sources[0] download_rule, download_direct and update_interval are only used with url`},
		{"list_format_without_content", `lists: [{name: cn, entries: [cn.example], sources: [{format: geosite, options: {code: [cn]}}]}]`, `lists[0]: sources[0] has neither file nor url`},
		{"match_list_of_a_not", `rules: [{name: auto, forward: {routes: [{match: {or: [{port: ["80"]}, {not: [{list: [home]}]}]}}]}}], lists: [{name: work, entries: [work.example]}]`, `rules[0].forward.routes[0].match.list "home" is not one of lists`},
		{"match_without_conditions", `rules: [{name: auto, forward: {routes: [{match: {not: [{}]}}]}}], lists: [{name: work, entries: [work.example]}]`, `rules[0].forward.routes[0].match.not[0] has no conditions`},
		{"match_kind_of_an_or", `rules: [{name: auto, forward: {routes: [{match: {and: [{or: [{colour: [red]}]}]}}]}}], lists: [{name: work, entries: [work.example]}]`, `rules[0].forward.routes[0].match.and[0].or[0].colour is not a kind of condition`},
		{"list_abp_option", `lists: [{name: x, sources: [{file: a.txt, format: abp, options: {result: proxy}}]}]`, `lists[0]: sources[0] format abp: option "result" is unknown`},
		{"list_autoproxy_option", `lists: [{name: x, sources: [{file: a.txt, format: autoproxy, options: {tag: cn}}]}]`, `lists[0]: sources[0] format autoproxy: option "tag" is unknown`},
		{"list_tagged_option", `lists: [{name: x, sources: [{file: a.dat, format: geosite, options: {code: cn, result: proxy}}]}]`, `lists[0]: sources[0] format geosite: option "result" is unknown`},
		// Of what is downloaded.
		{"list_download_direct_without_url", `rules: [{name: p, listen: {port: 1}}, {name: fixed, listen: {port: 2}, forward: {port: 3}}], defaults: {download_rule: p}, lists: [{name: ads, sources: [{file: "./ads.txt", download_direct: true}]}]`, `lists[0]: sources[0] download_rule, download_direct and update_interval are only used with url`},
		{"hosts_file_download_direct_without_url", `rules: [{name: p, listen: {port: 1}}, {name: fixed, listen: {port: 2}, forward: {port: 3}}], dns: {groups: [{name: g, servers: [1.1.1.1], hosts_files: [{file: "./hosts", download_direct: true}]}]}`, `dns.groups[0].hosts_files[0] download_rule, download_direct and update_interval are only used with url`},
		// Of the DNS.
		{"dns_server_of_the_disabled_family", `dns: {groups: [{name: d, default: true, servers: ["tcp://[2606:4700::1111]:53"]}]}, ip: {disable_ipv6: true}`, `dns.groups[0].servers[0] "tcp://[2606:4700::1111]:53" is an IPv6 address, the family ip.disable_ipv6 leaves out`},
		{"dns_mapped_server_without_ipv4", `dns: {groups: [{name: d, default: true, servers: ["[::ffff:1.1.1.1]:53"]}]}, ip: {disable_ipv4: true}`, `dns.groups[0].servers[0] "[::ffff:1.1.1.1]:53" is an IPv4 address`},
		{"dns_servers_repeated", `dns: {groups: [{name: d, default: true, servers: ["tls://1.1.1.1", "8.8.8.8:53", "tls://1.1.1.1:853"]}]}`, `dns.groups[0].servers[2] "tls://1.1.1.1:853" repeats dns.groups[0].servers[0]`},
		{"dns_servers_repeated_as_udp", `dns: {groups: [{name: d, default: true, servers: ["8.8.8.8:53", "udp://8.8.8.8"]}]}`, `dns.groups[0].servers[1] "udp://8.8.8.8" repeats dns.groups[0].servers[0]`},
		{"dns_servers_repeated_without_the_port", `dns: {groups: [{name: d, default: true, servers: ["8.8.8.8:53", 8.8.8.8]}]}`, `dns.groups[0].servers[1] "8.8.8.8" repeats dns.groups[0].servers[0]`},
		{"dns_servers_unknown_scheme", `dns: {groups: [{name: d, default: true, servers: ["8.8.8.8:53", "https://dns.google/dns-query"]}]}`, `dns.groups[0].servers[1] "https://dns.google/dns-query" scheme "https" is unknown`},
		{"dns_servers_of_the_disabled_family", `dns: {groups: [{name: d, default: true, servers: ["tls://1.1.1.1"]}]}, ip: {disable_ipv4: true}`, `dns.groups[0].servers[0] "tls://1.1.1.1" is an IPv4 address, the family ip.disable_ipv4 leaves out`},
		{"dns_udp_server_of_a_name", `dns: {groups: [{name: d, default: true, servers: ["dns.example:53"]}]}`, `dns.groups[0].servers[0] "dns.example:53" is a UDP server`},
		{"dns_server_port_zero", `dns: {groups: [{name: d, default: true, servers: ["tcp://1.1.1.1:0"]}]}`, `dns.groups[0].servers[0] "tcp://1.1.1.1:0" port must be a number from 1 to 65535`},
		{"dns_server_leading_space", `dns: {groups: [{name: d, default: true, servers: [" 1.1.1.1:53"]}]}`, `dns.groups[0].servers[0] " 1.1.1.1:53" must not start or end with whitespace`},
		{"dns_server_dns.example:5353", `dns: {groups: [{name: g, servers: ["dns.example:5353"]}]}`, `dns.groups[0].servers[0] "dns.example:5353" is a UDP server`},
		{"dns_server_udp://dns.example", `dns: {groups: [{name: g, servers: ["udp://dns.example"]}]}`, `dns.groups[0].servers[0] "udp://dns.example" is a UDP server`},
		{"dns_server_udp://1.1.1.1?sni=x", `dns: {groups: [{name: g, servers: ["udp://1.1.1.1?sni=x"]}]}`, `dns.groups[0].servers[0] "udp://1.1.1.1?sni=x" has an unknown parameter "sni"`},
		{"dns_server_dns.example", `dns: {groups: [{name: g, servers: ["dns.example"]}]}`, `dns.groups[0].servers[0] "dns.example" is a UDP server`},
		{"dns_server_2606:4700::1111", `dns: {groups: [{name: g, servers: ["2606:4700::1111"]}]}`, `dns.groups[0].servers[0] "2606:4700::1111" must be host or host:port`},
		{"dns_server_1.1.1.1:", `dns: {groups: [{name: g, servers: ["1.1.1.1:"]}]}`, `dns.groups[0].servers[0] "1.1.1.1:" port must be a number from 1 to 65535`},
		{"dns_server_tcp://", `dns: {groups: [{name: g, servers: ["tcp://"]}]}`, `dns.groups[0].servers[0] "tcp://" must be host or host:port`},
		{"dns_server_tls://2606:4700::1111", `dns: {groups: [{name: g, servers: ["tls://2606:4700::1111"]}]}`, `dns.groups[0].servers[0] "tls://2606:4700::1111" must be host or host:port`},
		{"dns_server_tls://[1.1.1.1]", `dns: {groups: [{name: g, servers: ["tls://[1.1.1.1]"]}]}`, `dns.groups[0].servers[0] "tls://[1.1.1.1]" must be host or host:port`},
		{"dns_server_tls://[::1", `dns: {groups: [{name: g, servers: ["tls://[::1"]}]}`, `dns.groups[0].servers[0] "tls://[::1" must be host or host:port`},
		{"dns_server_tls://dns.google:", `dns: {groups: [{name: g, servers: ["tls://dns.google:"]}]}`, `dns.groups[0].servers[0] "tls://dns.google:" port must be a number from 1 to 65535`},
		{"dns_server_tls://dns.google:0", `dns: {groups: [{name: g, servers: ["tls://dns.google:0"]}]}`, `dns.groups[0].servers[0] "tls://dns.google:0" port must be a number from 1 to 65535`},
		{"dns_server_tls://dns.google/dns-query", `dns: {groups: [{name: g, servers: ["tls://dns.google/dns-query"]}]}`, `dns.groups[0].servers[0] "tls://dns.google/dns-query" must be tls://host[:port]`},
		{"dns_server_tls://user@dns.google", `dns: {groups: [{name: g, servers: ["tls://user@dns.google"]}]}`, `dns.groups[0].servers[0] "tls://user@dns.google" must be tls://host[:port]`},
		{"dns_server_tls://dns.google?sni=", `dns: {groups: [{name: g, servers: ["tls://dns.google?sni="]}]}`, `dns.groups[0].servers[0] "tls://dns.google?sni=" must give sni one name`},
		{"dns_server_tls://dns.google?sni=a&sni=b", `dns: {groups: [{name: g, servers: ["tls://dns.google?sni=a&sni=b"]}]}`, `dns.groups[0].servers[0] "tls://dns.google?sni=a&sni=b" must give sni one name`},
		{"dns_server_tls://dns.google?insecure=1", `dns: {groups: [{name: g, servers: ["tls://dns.google?insecure=1"]}]}`, `dns.groups[0].servers[0] "tls://dns.google?insecure=1" has an unknown parameter "insecure"`},
		{"dns_server_tcp://dns.google?sni=dns.google", `dns: {groups: [{name: g, servers: ["tcp://dns.google?sni=dns.google"]}]}`, `dns.groups[0].servers[0] "tcp://dns.google?sni=dns.google" has an unknown parameter "sni"`},
		{"dns_server_quic://1.1.1.1", `dns: {groups: [{name: g, servers: ["quic://1.1.1.1"]}]}`, `dns.groups[0].servers[0] "quic://1.1.1.1" scheme "quic" is unknown`},
		{"dns_server_tls://dns.google_trailing_space", `dns: {groups: [{name: g, servers: ["tls://dns.google "]}]}`, `dns.groups[0].servers[0] "tls://dns.google " must not start or end with whitespace`},
		{"capture_dns_group_of_a_disabled_family", `dns: {groups: [{name: g, servers: ["[2606:4700::1111]"]}]}, ip: {disable_ipv6: true}, tproxy: {dns: g}`, `dns.groups[0].servers[0] "[2606:4700::1111]" is an IPv6 address`},
		{"dns_group_hosts_invalid", `dns: {groups: [{name: g, servers: [1.1.1.1], hosts: {nas.lan: "192.168.1"}}]}`, `dns.groups[0].hosts["nas.lan"][0] "192.168.1" must be an IP address`},
		{"dns_group_hosts_file_without_source", `dns: {groups: [{name: g, servers: [1.1.1.1], hosts_files: [{file: "./hosts"}, {}]}]}`, `dns.groups[0].hosts_files[1] has neither file nor url`},
		{"dns_group_hosts_file_interval", `dns: {groups: [{name: g, servers: [1.1.1.1], hosts_files: [{url: "https://example.com/hosts", update_interval: "5m"}]}]}`, `dns.groups[0].hosts_files[0].update_interval 5m0s is shorter than 1h0m0s`},
		{"hosts_domain_with_a_quote", `dns: {groups: [{name: d, hosts: {'a"b': 192.0.2.1}}]}`, `dns.groups[0].hosts["a\"b"]`},
		{"hosts_domain_invalid", `dns: {groups: [{name: d, hosts: {Example.com: 192.0.2.1}}]}`, `dns.groups[0].hosts["Example.com"]: "Example.com" has "E"`},
		{"hosts_domain_with_a_trailing_dot", `dns: {groups: [{name: d, hosts: {example.com.: 192.0.2.1}}]}`, `dns.groups[0].hosts["example.com."]: "example.com." ends with a dot`},
		{"hosts_without_address", `dns: {groups: [{name: d, hosts: {example.com: []}}]}`, `dns.groups[0].hosts["example.com"] has no address`},
		{"hosts_address_invalid", `dns: {groups: [{name: d, hosts: {example.com: [192.0.2.1, "192.0.2"]}}]}`, `dns.groups[0].hosts["example.com"][1] "192.0.2" must be an IP address`},
		{"hosts_address_of_a_zone", `dns: {groups: [{name: d, hosts: {example.com: "fe80::1%eth0"}}]}`, `dns.groups[0].hosts["example.com"][0] "fe80::1%eth0" must be an IP address`},
		{"hosts_address_repeated", `dns: {groups: [{name: d, hosts: {example.com: [192.0.2.1, "2001:db8::1", "::ffff:192.0.2.1"]}}]}`, `dns.groups[0].hosts["example.com"][2] "::ffff:192.0.2.1" repeats dns.groups[0].hosts["example.com"][0]`},
		// Of the fake addresses.
		{"fake_ip_range_not_a_network", `fake_ip: {ranges: [198.19.0.0]}`, `fake_ip.ranges[0] "198.19.0.0" must be a network`},
		{"fake_ip_range_with_address_bits", `fake_ip: {ranges: ["198.19.0.1/16"]}`, `fake_ip.ranges[0] "198.19.0.1/16" must be a network, as 198.19.0.0/16, without the bits of an address`},
		{"fake_ip_range_mapped", `fake_ip: {ranges: ["::ffff:198.19.0.0/112"]}`, `fake_ip.ranges[0] "::ffff:198.19.0.0/112" must be a network`},
		{"fake_ip_two_ranges_of_a_family", `fake_ip: {ranges: ["198.19.0.0/16", "fd00:1::/64", "10.0.0.0/8"]}`, `fake_ip.ranges[2] "10.0.0.0/8" is the second range of its family`},
		{"fake_ip_range_too_small", `fake_ip: {ranges: ["fd00:1::/127"]}`, `fake_ip.ranges[0] "fd00:1::/127" holds too few addresses`},
		{"fake_ip_range_unrouted", `fake_ip: {ranges: ["169.254.0.0/16"]}`, `fake_ip.ranges[0] "169.254.0.0/16" overlaps 169.254.0.0/16`},
		{"fake_ip_range_over_the_tun", `fake_ip: {enabled: true, ranges: ["198.18.0.0/15"]}`, `fake_ip.ranges 198.18.0.0/15 overlaps the subnet of the TUN address 198.18.0.1/30`},
		{"fake_ip_default_range_over_the_tun", `fake_ip: {enabled: true}, tun: {addresses: ["198.19.0.1/24"]}`, `fake_ip.ranges 198.19.0.0/16 overlaps the subnet of the TUN address 198.19.0.1/24`},
		{"fake_ip_filter_invalid", `fake_ip: {filter: [example.com, Example.org]}`, `fake_ip.filter[1] "Example.org"`},
		// Of the transparent proxy.
		{"tun_name_with_slash", `tun: {name: a/b}`, `tun.name "a/b" must not contain slashes nor start or end with whitespace`},
		{"tun_name_with_space", `tun: {name: " a"}`, `tun.name " a" must not contain slashes nor start or end with whitespace`},
		{"tun_address_without_prefix", `tun: {addresses: [10.0.0.1]}`, `tun.addresses[0] "10.0.0.1" must be an address with its prefix length`},
		{"tun_two_ipv4_addresses", `tun: {addresses: ["10.0.0.1/24", "fd00::1/64", "10.0.1.1/24"]}`, `tun.addresses[2] "10.0.1.1/24" is the second address of its family`},
		{"tun_mtu_too_small", `tun: {mtu: 576}`, `tun.mtu 576 is out of range`},
		{"tun_mixed_stack_without_a_peer", `tun: {addresses: ["10.0.0.1/31", "fd00::1/128"], stack: mixed}`, `tun.stack "mixed" needs an address of a family ip keeps whose subnet holds another`},
		{"tun_mixed_stack_peered_in_the_disabled_family_only", `ip: {disable_ipv4: true}, tun: {addresses: ["10.0.0.1/30", "fd00::1/128"], stack: mixed}`, `tun.stack "mixed" needs an address of a family ip keeps whose subnet holds another`},
		{"tun_addresses_of_the_disabled_family_only", `ip: {disable_ipv6: true}, tun: {addresses: ["fd00::1/64"]}`, `tun.addresses has no IPv4 address, the one family left with ip.disable_ipv6 set`},
		{"tun_addresses_of_ipv4_only_without_ipv4", `ip: {disable_ipv4: true}, tun: {addresses: ["10.0.0.1/30"]}`, `tun.addresses has no IPv6 address, the one family left with ip.disable_ipv4 set`},
		{"tun_unknown_stack", `tun: {stack: lwip}`, `tun.stack "lwip" is unknown`},
		{"tun_bad_rule", `tun: {rules: ["tcp->example..com"]}`, `tun.rules[0]: rule "tcp->example..com": destination "example..com" has an empty label`},
		{"tun_unknown_set", `tun: {rules: ["pass->@office", tcp]}`, `tun.rules[0] "pass->@office" names the set "office"`},
		{"tun_bad_set_network", `tun: {sets: {office: [lan]}}`, `tun.sets.office[0] "lan" must be an IP or a CIDR`},
		{"tun_unreachable_rule", `tun: {rules: [tcp, "tcp->443"]}`, `tun.rules: rule 2 "tcp->443" is never reached`},
		{"tun_rules_capture_nothing", `tun: {rules: ["pass->@no_proxy"]}`, `tun.rules: no rule captures or rejects any traffic`},
		{"tproxy_rule_of_the_set_of_a_plugin_off_by_default", `tproxy: {rules: ["tcp->@tailscale"]}`, `tproxy.rules[0] "tcp->@tailscale" names the set "tailscale"`},
		{"tproxy_unreachable_rule", `tproxy: {rules: ["udp->53", "capture:udp->53"]}`, `tproxy.rules: rule 2 "udp->53" is never reached`},
		{"tproxy_unknown_backend", `tproxy: {backend: nft}`, `tproxy.backend "nft" is unknown`},
		{"tproxy_bad_rule", `tproxy: {rules: [tcp, "drop:udp"]}`, `tproxy.rules[1]: rule "drop:udp": unknown "drop"`},
		{"tproxy_unknown_set", `tproxy: {rules: ["pass->@office", tcp]}`, `tproxy.rules[0] "pass->@office" names the set "office"`},
		{"tproxy_unknown_source_set", `tproxy: {rules: ["tcp<-@lan"]}`, `tproxy.rules[0] "tcp<-@lan" names the set "lan"`},
		{"tproxy_bad_set_name", `tproxy: {sets: {"1st": ["10.0.0.0/8"]}}`, `tproxy.sets: the name "1st" is not made of lower-case letters`},
		{"tproxy_word_set_name", `tproxy: {sets: {local: ["10.0.0.0/8"]}}`, `tproxy.sets: the name "local" is a word of the rules`},
		{"tproxy_no_proxy_set", `tproxy: {sets: {no_proxy: ["10.0.0.0/8"]}}`, `tproxy.sets: "no_proxy" is a word of the rules and cannot be defined`},
		{"tproxy_empty_set", `tproxy: {sets: {office: []}}`, `tproxy.sets.office has no IP or CIDR`},
		{"tproxy_bad_set_network", `tproxy: {sets: {office: [lan]}}`, `tproxy.sets.office[0] "lan" must be an IP or a CIDR`},
		{"capture_set_of_the_runtime", `tun: {sets: {ip_off: ["10.0.0.0/8"]}}`, `tun.sets: "ip_off" is a word of the rules and cannot be defined`},
		{"capture_fake_ip_is_reserved", `tun: {sets: {fake_ip: ["10.0.0.0/8"]}}`, `tun.sets: "fake_ip" is a word of the rules and cannot be defined`},
		// Of UDP.
		{"udp_mode_upper_case", `udp: {mode: PROXY}`, `udp.mode "PROXY" is unknown`},
		{"udp_mode_leading_space", `udp: {mode: " proxy"}`, `udp.mode " proxy" is unknown`},
		{"udp_mode_auto", `udp: {mode: auto}`, `udp.mode "auto" is unknown`},
		{"udp_nat_underscore", `udp: {nat: full_cone}`, `udp.nat "full_cone" is unknown`},
		// The rule of Tailscale before those of the settings does not shift them.
		{"tun_bad_rule_with_tailscale", `compatibility: {tailscale: true}, tun: {rules: [tcp, "drop:udp"]}`, `tun.rules[1]: rule "drop:udp": unknown "drop"`},
		// Of disabled rules, which are checked while they are edited.
		{"disabled_listen_way_empty", `rules: [{name: a, disabled: true, listen: {way: [{lb: [""]}]}}]`, `rules[0].listen.way[0] has an empty proxy URL`},
		{"disabled_listen_way_unknown_node", `rules: [{name: a}, {name: b, disabled: true, listen: {way: [{lb: [nope]}]}}]`, `rules[1].listen.way[0]: "nope" is neither a proxy URL`},
		{"disabled_listen_way_invalid_url", `rules: [{name: a, disabled: true, listen: {way: [{lb: ["://x"]}]}, forward: {port: 22}}]`, `rules[0].listen.way[0]: invalid proxy URL "://x"`},
		{"disabled_password_without_username", `rules: [{name: a, disabled: true, listen: {password: secret}}]`, `rules[0].listen.password is set but username is empty`},
		{"disabled_unknown_protocol", `rules: [{name: a, disabled: true, listen: {protocols: [{type: quic}]}}]`, `rules[0].listen.protocols[0].type "quic" is unknown`},
		{"disabled_rule_loop", `rules: [{name: a, disabled: true, forward: {routes: [{rule: a}]}}]`, `rules[0].forward.routes lead back round a loop of rules: a → a`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := check(t, "{"+test.text+"}")
			if err == nil || !strings.HasPrefix(err.Error(), test.want) {
				t.Fatalf("refused as %v, want %q", err, test.want)
			}
			if name := foreign.FindString(err.Error()); name != "" {
				t.Errorf("%q names %q of the runtime", err, name)
			}
		})
	}
}
