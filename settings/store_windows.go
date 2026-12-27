package settings

import "io/fs"

// restrictMode does nothing: Windows has no Unix permission bits, and the ACL a file inherits from the user's
// profile already keeps other users out.
func restrictMode(string, fs.FileMode) {}
