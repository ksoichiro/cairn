package prism

import "errors"

// ErrLaunchNotConfirmed means the launch request was handed to Prism Launcher
// but no new game process appeared in time.
var ErrLaunchNotConfirmed = errors.New("launch was requested, but the game did not start")
