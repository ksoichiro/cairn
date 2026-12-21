//go:build !darwin

package tui

import "errors"

func makeRaw(int) (func(), error) {
	return nil, errors.New("the terminal UI supports macOS only")
}

func termSize(int) (int, int) { return 80, 24 }
