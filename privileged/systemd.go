package privileged

import (
	"fmt"
	"strings"
)

// The units of the privileged service on systemd: the socket, which systemd listens on from boot, and the service, which
// it starts when JumpWay connects to the socket, and which stops itself once it is done.
const (
	systemdSocketUnit  = serviceName + ".socket"
	systemdServiceUnit = serviceName + ".service"
)

// systemdSocket is the socket unit of the privileged service, listening on socket. Everyone may connect: the
// service serves only its user.
func systemdSocket(socket string) (string, error) {
	if err := checkSystemdWord(socket); err != nil {
		return "", err
	}
	return "# Written by JumpWay: the socket of the privileged service, which systemd starts the service on.\n" +
		"[Unit]\n" +
		"Description=Socket of " + serviceName + "\n" +
		"\n" +
		"[Socket]\n" +
		"ListenStream=" + socket + "\n" +
		"SocketMode=0666\n" +
		"RemoveOnStop=yes\n" +
		"\n" +
		"[Install]\n" +
		"WantedBy=sockets.target\n", nil
}

// systemdService is the service unit of the privileged service, which runs exe for user on the socket systemd hands it,
// started by its socket unit alone, and again after it failed.
func systemdService(exe, user string) (string, error) {
	args := append([]string{exe}, serviceArguments(user)...)
	for _, arg := range args {
		if err := checkSystemdWord(arg); err != nil {
			return "", err
		}
	}
	return "# Written by JumpWay: the privileged service, which its socket starts when JumpWay connects to it.\n" +
		"[Unit]\n" +
		"Description=" + serviceDescription(user) + "\n" +
		"Requires=" + systemdSocketUnit + "\n" +
		"After=" + systemdSocketUnit + "\n" +
		"StartLimitIntervalSec=0\n" +
		"\n" +
		"[Service]\n" +
		"ExecStart=" + strings.Join(args, " ") + "\n" +
		"Restart=on-failure\n" +
		"RestartSec=1\n", nil
}

// checkSystemdWord accepts what a unit can hold as it is: no space, quote, specifier or anything else that systemd would
// read otherwise.
func checkSystemdWord(s string) error {
	if s == "" || strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-", r))
	}) {
		return fmt.Errorf("%q cannot be written in a systemd unit", s)
	}
	return nil
}
