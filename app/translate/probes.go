package translate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/app/api"
)

// probePrefix starts the names of the proxies of the tests, and of no rule.
const probePrefix = "jumpway-probe-"

// probes writes a proxy for each proxy rule, each node and this machine, which the tests go through.
func (t *translator) probes() {
	if t.Probes == nil {
		return
	}
	add := func(via api.ProbeVia, way string, hops []boredconfig.Hop, through any) {
		// Of what it goes through, so that the name of one never means another way later.
		text, _ := json.Marshal([]any{via, through})
		sum := sha256.Sum256(text)
		name := probePrefix + hex.EncodeToString(sum[:8])
		if len(hops) != 0 {
			way = name
			t.out.Ways = append(t.out.Ways, boredconfig.Way{Name: way, Hops: hops})
		}
		t.out.Proxies = append(t.out.Proxies, boredconfig.Proxy{
			Name: name, Listen: "127.0.0.1:0", ForwardWay: way, Username: t.Probes.Username, Password: t.Probes.Password,
			Protocols: []boredconfig.Protocol{{Type: boredconfig.ProtocolHTTP}, {Type: boredconfig.ProtocolSOCKS5}},
		})
		t.names.entries[name] = Entry{Kind: KindProbe, Via: via}
	}
	ways := make(map[string]boredconfig.Way, len(t.out.Ways))
	for _, way := range t.out.Ways {
		ways[way.Name] = way
	}
	for _, rule := range t.conf.Rules {
		if rule.Forward.IsProxy() && (!rule.Disabled || t.Probes.Disabled[rule.Name]) {
			way := t.names.WayOf(rule.Name)
			add(api.ProbeVia{Rule: rule.Name}, way, nil, ways[way])
		}
	}
	for _, server := range t.out.Servers {
		add(api.ProbeVia{Node: server.Name}, "", []boredconfig.Hop{{server.Name}}, server)
	}
	add(api.ProbeVia{}, "", nil, nil)
}
