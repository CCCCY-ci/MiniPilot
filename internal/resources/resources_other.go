//go:build !windows

package resources

import "errors"

func Print(detail bool, emit func(any)) error {
	return errors.New("process resource sampling currently requires Windows")
}
