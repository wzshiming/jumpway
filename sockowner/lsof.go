package sockowner

import (
	"bufio"
	"io"
	"net/netip"
	"strconv"
	"strings"
)

// lsofSocket is a connected socket from `lsof -F pcn` output.
type lsofSocket struct {
	socket
	process Process
}

func parseLsof(reader io.Reader) []lsofSocket {
	var sockets []lsofSocket
	var process Process
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ := strconv.Atoi(line[1:])
			process = Process{PID: pid}
		case 'c':
			process.Name = line[1:]
		case 'n':
			localText, remoteText, connected := strings.Cut(line[1:], "->")
			if !connected || process.PID <= 0 {
				continue
			}
			local, err := netip.ParseAddrPort(localText)
			if err != nil {
				continue
			}
			remote, err := netip.ParseAddrPort(remoteText)
			if err != nil {
				continue
			}
			sockets = append(sockets, lsofSocket{
				socket:  socket{local: normalize(local), remote: normalize(remote)},
				process: process,
			})
		}
	}
	return sockets
}
