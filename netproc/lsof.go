package netproc

import (
	"bufio"
	"io"
	"net/netip"
	"strconv"
	"strings"
)

// parseLsof reads the output of lsof -F pctPn: connected TCP sockets, and UDP sockets bound to a port.
func parseLsof(reader io.Reader) map[Socket]Process {
	owners := make(map[Socket]Process)
	var process Process
	var family, protocol string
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
		case 'f':
			family, protocol = "", ""
		case 't':
			family = line[1:]
		case 'P':
			protocol = strings.ToLower(line[1:])
		case 'n':
			local, _, connected := strings.Cut(line[1:], "->")
			if process.PID <= 0 || !(protocol == "tcp" && connected || protocol == "udp") {
				continue
			}
			if rest, wildcard := strings.CutPrefix(local, "*:"); wildcard {
				switch family {
				case "IPv4":
					local = "0.0.0.0:" + rest
				case "IPv6":
					local = "[::]:" + rest
				}
			}
			address, err := netip.ParseAddrPort(local)
			if err == nil {
				owners[Socket{protocol, netip.AddrPortFrom(address.Addr().Unmap(), address.Port())}] = process
			}
		}
	}
	return owners
}
