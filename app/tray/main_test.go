package tray

import "github.com/wzshiming/jumpway/app/supervisor/supervisortest"

// runRuntime runs the runtime, which the app under test starts as a process of this executable, where this is one.
func runRuntime() { supervisortest.Main() }
