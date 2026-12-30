package ipc

import (
	"fmt"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func Path(port int) (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("\\\\.\\pipe\\minipilot-v1-%s-%d", u.User.Sid.String(), port), nil
}
func Listen(path string) (net.Listener, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(path, &winio.PipeConfig{InputBufferSize: 65536, OutputBufferSize: 65536, SecurityDescriptor: "D:P(A;;GA;;;" + u.User.Sid.String() + ")"})
}
func Dial(path string, timeout time.Duration) (net.Conn, error) {
	return winio.DialPipe(path, &timeout)
}
