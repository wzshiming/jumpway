package icon

import _ "embed"

// Black is the tray icon in black, a PNG for a light system theme.
//
//go:embed icon_black.png
var Black []byte

// White is the tray icon in white, a PNG for a dark system theme.
//
//go:embed icon_white.png
var White []byte

// Gray is the tray icon in gray, a PNG for when the system theme is unknown.
//
//go:embed icon_gray.png
var Gray []byte
