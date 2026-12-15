package geoip

import (
	"testing"
	"time"
)

func TestSettingsValidate(t *testing.T) {
	for _, s := range []Settings{
		{},
		{CountrySource: "sapics-dbip-city", ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: time.Hour},
		{CountrySource: "iptoasn-ip2asn-country"},
	} {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	for _, s := range []Settings{
		{CountrySource: "sapics-origin-asn"},
		{ASNSource: "sapics-geolite2-country"},
		{CountrySource: "sapics-asn-country"},
		{UpdateInterval: time.Minute},
		{UpdateInterval: -time.Hour},
	} {
		if err := s.Validate(); err == nil {
			t.Errorf("%+v accepted", s)
		}
	}
}
