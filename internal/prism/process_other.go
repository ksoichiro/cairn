//go:build !darwin

package prism

import "errors"

var errUnsupported = errors.New("process operations require macOS")

func RunningInstances([]Instance) (map[string]bool, error) { return nil, errUnsupported }
func Launch(string, string) error                          { return errUnsupported }
func LaunchAndWait(string, string) error                   { return errUnsupported }
func Stop(string, string) error                            { return errUnsupported }
