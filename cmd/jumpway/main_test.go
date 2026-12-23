package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wzshiming/jumpway/settings"
)

func TestHeadlessMode(t *testing.T) {
	for _, tc := range []struct {
		name      string
		config    string // empty: no config file, which gets the default one
		noDesktop bool   // a system service with no desktop
		want      bool
	}{
		{name: "default config", want: false},
		{name: "tray absent", config: "rules: []\n", want: false},
		{name: "tray true", config: "tray: true\n", want: false},
		{name: "tray false", config: "tray: false\n", want: true},
		{name: "no desktop with tray true", config: "tray: true\n", noDesktop: true, want: true},
		{name: "tray false in a config with an error", config: "tray: false\nrules: [\n", want: true},
		{name: "unreadable config", config: "tray: [\n", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := settings.NewStore(t.TempDir())
			if tc.config != "" {
				if err := os.MkdirAll(filepath.Dir(store.Path()), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(store.Path(), []byte(tc.config), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if got := headlessMode(store, tc.noDesktop); got != tc.want {
				t.Fatalf("headlessMode = %v, want %v", got, tc.want)
			}
		})
	}
}
