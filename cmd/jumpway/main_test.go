package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/daemon"
)

func TestHeadlessMode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string // empty: no config file, which gets the default one
		args   []string
		want   bool
	}{
		{name: "default config", want: false},
		{name: "tray absent", config: "rules: []\n", want: false},
		{name: "tray true", config: "tray: true\n", want: false},
		{name: "tray false", config: "tray: false\n", want: true},
		{name: "headless command", config: "tray: true\n", args: []string{daemon.HeadlessCommand}, want: true},
		{name: "unreadable config", config: "tray: [\n", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := config.NewStore(t.TempDir())
			if tc.config != "" {
				if err := os.MkdirAll(filepath.Dir(store.Path()), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(store.Path(), []byte(tc.config), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if got := headlessMode(tc.args, store); got != tc.want {
				t.Fatalf("headlessMode(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
