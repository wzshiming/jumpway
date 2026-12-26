package supervisor

import (
	"fmt"
	"io"
	"os"

	"github.com/wzshiming/jumpway/privileged/asuser"
)

// readFile reads path, which the user may have made anything, as user: a regular file of no more than most bytes.
func readFile(user *asuser.User, path string, most int64) ([]byte, error) {
	file, size, err := openFile(user, path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if size > most {
		return nil, tooLong(path, most)
	}
	// It may grow meanwhile.
	data, err := io.ReadAll(io.LimitReader(file, most+1))
	if err == nil && int64(len(data)) > most {
		err = tooLong(path, most)
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

func tooLong(path string, most int64) error {
	return fmt.Errorf("%s is longer than %d bytes", path, most)
}

// openFile opens path, a regular file, for reading as user, and tells its size. It does not wait, as for the writer of a
// FIFO.
func openFile(user *asuser.User, path string) (*os.File, int64, error) {
	file, err := asuser.Do(user, func() (*os.File, error) { return open(path) })
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = &os.PathError{Op: "read", Path: path, Err: fmt.Errorf("not a regular file (%s)", info.Mode())}
	}
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}
