package devtools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func Executable() (string, error) {
	for _, view := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\微信开发者工具`, registry.QUERY_VALUE|view)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("DisplayIcon")
		k.Close()
		path = strings.Trim(strings.TrimSuffix(path, ",0"), "\"")
		if err != nil || !filepath.IsAbs(path) || filepath.Base(path) != "微信开发者工具.exe" {
			continue
		}
		if f, e := os.Stat(path); e == nil && f.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", errors.New("WeChat DevTools executable not found; start IDE manually")
}
