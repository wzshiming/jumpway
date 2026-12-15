package privileged

import "time"

// SessionCommand is the subcommand of jumpway that runs the session: `jumpway privileged-session <where to connect>`,
// which JumpWay starts behind the administrator prompt, once, the first time it needs the privileges.
const SessionCommand = "privileged-session"

// sessionCommands are what the session starts: the helpers of the TUN and TPROXY entries, and the privileged service's
// install and remove, so that ticking or unticking Keep Administrator Authorization asks for nothing more either.
var sessionCommands = append([]string{Command}, helperCommands...)

// sessionRequest asks the session to start its executable, which has to be Exe, with Args.
type sessionRequest struct {
	ID   uint64   `json:"id"`
	Exe  string   `json:"exe"`
	Args []string `json:"args"`
}

// sessionReply answers the sessionRequest of ID: first whether its helper Started, or the Error why not, then, once it
// started, that it Exited, with its Code and the end of its Stderr.
type sessionReply struct {
	ID      uint64 `json:"id"`
	Started bool   `json:"started,omitempty"`
	Error   string `json:"error,omitempty"`
	Exited  bool   `json:"exited,omitempty"`
	Code    int    `json:"code,omitempty"`
	Stderr  string `json:"stderr,omitempty"`
}

// writeTimeout bounds how long either side of the session waits to write a request or a reply, so that a peer that
// stopped reading cannot block it for good.
const writeTimeout = 10 * time.Second
