// The kern.procargs2 parser is built on every platform, not just macOS, so that
// the tests cover it everywhere.

package sockowner

import (
	"bytes"
	"encoding/binary"
	"errors"
)

// procArgsPath returns the executable path of the process whose kern.procargs2 sysctl reads data: the argument count,
// a native int, and then the path the process was executed from, ended by a NUL, before the padding and arguments.
func procArgsPath(data []byte) (string, error) {
	if len(data) < 4 || int32(binary.NativeEndian.Uint32(data)) < 0 {
		return "", errors.New("kern.procargs2: malformed")
	}
	path, _, ended := bytes.Cut(data[4:], []byte{0})
	if !ended || len(path) == 0 {
		return "", errors.New("kern.procargs2: no executable path")
	}
	return string(path), nil
}
