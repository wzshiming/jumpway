package i18n

import "testing"

// BenchmarkConnect measures a constant message, as each connection logs one.
func BenchmarkConnect(b *testing.B) {
	b.Cleanup(func() { SetLanguage("") })
	for _, code := range Languages {
		b.Run(code, func(b *testing.B) {
			SetLanguage(code)
			b.ReportAllocs()
			for b.Loop() {
				_ = Connect()
			}
		})
	}
}

// BenchmarkListen measures a message with an argument, which is translated on every call.
func BenchmarkListen(b *testing.B) {
	b.Cleanup(func() { SetLanguage("") })
	SetLanguage(Chinese)
	b.ReportAllocs()
	for b.Loop() {
		_ = Listen("127.0.0.1:1080")
	}
}
