package keepalive

import "time"

// RestartDelay is how long the service manager waits before it restarts a failed service.
const RestartDelay = time.Second
