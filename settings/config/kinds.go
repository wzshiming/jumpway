package config

import (
	"strings"

	"github.com/wzshiming/bored"
)

// Kind is a kind of condition of a route, see Match, as the interfaces offer it.
type Kind struct {
	// Name is the key of the kind in a match.
	Name string
	// Values are the values a kind is chosen from; a kind without them takes what is written.
	Values []string
	// Sniffs tells that the kind may need what the client sends first.
	Sniffs bool
}

// KindList is the kind that matches by the lists of the config.
const KindList = "list"

// Private is the value of the kind geoip that matches the addresses not routed on the Internet.
const Private = "private"

// Networks and Protocols are the values of the kinds network and protocol, the latter the protocols sniffing tells.
var (
	Networks  = valuesOf("network")
	Protocols = valuesOf("protocol")
)

// valuesOf are the values of the kind name of the runtime.
func valuesOf(name string) []string {
	for _, kind := range bored.RouteKinds() {
		if kind.Name == name {
			return kind.Values
		}
	}
	return nil
}

// Countries are the country codes of ISO 3166-1 alpha-2, as a route writes them: those the kind geoip offers to
// choose among. It matches any code of two letters, for a database may tell another.
var Countries = strings.Fields(`
	ad ae af ag ai al am ao aq ar as at au aw ax az
	ba bb bd be bf bg bh bi bj bl bm bn bo bq br bs bt bv bw by bz
	ca cc cd cf cg ch ci ck cl cm cn co cr cu cv cw cx cy cz
	de dj dk dm do dz
	ec ee eg eh er es et
	fi fj fk fm fo fr
	ga gb gd ge gf gg gh gi gl gm gn gp gq gr gs gt gu gw gy
	hk hm hn hr ht hu
	id ie il im in io iq ir is it
	je jm jo jp
	ke kg kh ki km kn kp kr kw ky kz
	la lb lc li lk lr ls lt lu lv ly
	ma mc md me mf mg mh mk ml mm mn mo mp mq mr ms mt mu mv mw mx my mz
	na nc ne nf ng ni nl no np nr nu nz
	om
	pa pe pf pg ph pk pl pm pn pr ps pt pw py
	qa
	re ro rs ru rw
	sa sb sc sd se sg sh si sj sk sl sm sn so sr ss st sv sx sy sz
	tc td tf tg th tj tk tl tm tn to tr tt tv tw tz
	ua ug um us uy uz
	va vc ve vg vi vn vu
	wf ws
	ye yt
	za zm zw
`)

// Kinds are the kinds of condition the runtime knows, sorted by name.
var Kinds = kinds()

// kinds are those of the runtime, with the countries to choose among for geoip, which takes others too.
func kinds() []Kind {
	var all []Kind
	for _, kind := range bored.RouteKinds() {
		if kind.Name == "geoip" {
			kind.Values = append([]string{Private}, Countries...)
		}
		all = append(all, Kind(kind))
	}
	return all
}

// The keys of a match that put matches together.
const (
	opNot = "not"
	opAnd = "and"
	opOr  = "or"
)
