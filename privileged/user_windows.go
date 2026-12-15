package privileged

import "golang.org/x/sys/windows"

// currentUser is the SID of the account this process runs as.
func currentUser() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

// invokingUser is the account this process runs as: an elevated process cannot tell which account asked for it.
func invokingUser() (string, error) { return currentUser() }
