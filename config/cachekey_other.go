//go:build !windows

package config

// fileSafeKey keeps key as it is: every character is allowed in file names here.
func fileSafeKey(key string) string {
	return key
}
