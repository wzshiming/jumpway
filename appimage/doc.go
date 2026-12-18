// Package appimage tells whether JumpWay runs from an AppImage, and which file the AppImage is.
//
// The runtime of an AppImage mounts the image with FUSE, or extracts it with --appimage-extract-and-run, runs JumpWay
// from there, and sets APPIMAGE to the absolute path of the image and APPDIR to the mount. That copy of JumpWay serves
// the user who ran the image alone, and only while what it started runs: FUSE lets no other user read the mount, root
// included, and the runtime unmounts it, or deletes the extraction, once they all exit. What runs JumpWay as root, as
// the administrator prompt does, or after this process exits, as an OS service does, runs the image instead, which
// mounts itself again.
package appimage
