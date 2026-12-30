//go:build !windows

package devtools

import "errors"

func Executable() (string, error) {
	return "", errors.New("automatic launch is Windows-only; start IDE and specify -ide PORT")
}
