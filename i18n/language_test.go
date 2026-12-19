package i18n

import (
	"testing"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

func TestMatch(test *testing.T) {
	for tag, want := range map[string]string{
		"en":         English,
		"en-US":      English,
		"zh":         Chinese,
		"zh-CN":      Chinese,
		"zh-Hans-CN": Chinese,
		"zh-SG":      Chinese,
		"fr-FR":      English,
		"und":        English,
	} {
		if got := match(language.Make(tag)); got != want {
			test.Errorf("match(%s) = %q, want %q", tag, got, want)
		}
	}
}

func TestSetLanguage(test *testing.T) {
	test.Cleanup(func() { SetLanguage("") })
	SetLanguage(Chinese)
	if got := CurrentLanguage(); got != Chinese {
		test.Fatalf("language = %q, want %q", got, Chinese)
	}
	if got := Off(); got != "关闭" {
		test.Fatalf("Off() = %q in Chinese", got)
	}
	SetLanguage(English)
	if got := Off(); got != "Off" {
		test.Fatalf("Off() = %q in English", got)
	}
	SetLanguage("fr")
	if got := CurrentLanguage(); got != SystemLanguage() {
		test.Fatalf("language of an unknown code = %q, want the system's %q", got, SystemLanguage())
	}
	SetLanguage("")
	if got := CurrentLanguage(); got != SystemLanguage() {
		test.Fatalf("language of no code = %q, want the system's %q", got, SystemLanguage())
	}
}

func TestCachedFollowsLanguage(test *testing.T) {
	test.Cleanup(func() { SetLanguage("") })
	SetLanguage(English)
	for range 2 {
		if got := Connect(); got != "Connect" {
			test.Fatalf("Connect() = %q in English", got)
		}
	}
	SetLanguage(Chinese)
	want := message.NewPrinter(language.Chinese).Sprintf("Connect")
	if want == "Connect" {
		test.Fatalf("Connect has no Chinese translation to tell the languages apart")
	}
	for range 2 {
		if got := Connect(); got != want {
			test.Fatalf("Connect() = %q in Chinese after English, want %q", got, want)
		}
	}
	SetLanguage(English)
	if got := Connect(); got != "Connect" {
		test.Fatalf("Connect() = %q in English after Chinese", got)
	}
}
