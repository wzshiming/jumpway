package keepalive

import "time"

// windowsDelays are the delays of the restart actions of a Windows service; Windows repeats the last one for every
// later failure.
var windowsDelays = []time.Duration{RestartDelay}

// windowsResetPeriod is how long, in seconds, a Windows service runs without failing before its failure count resets.
const windowsResetPeriod = 24 * 60 * 60
