package hosts

import (
	"cmp"
	"os"
	"path/filepath"
)

// SystemPath is the path of the hosts file of the system: drivers\etc\hosts under the System32 folder of Windows.
func SystemPath() string {
	return filepath.Join(cmp.Or(os.Getenv("SystemRoot"), `C:\Windows`), "System32", "drivers", "etc", "hosts")
}
