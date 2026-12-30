package resources

import (
	"errors"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type processStats struct {
	PID     uint32 `json:"pid"`
	Private uint64 `json:"privateKiB"`
	Working uint64 `json:"workingKiB"`
	Handles uint32 `json:"handles"`
}

// A single system snapshot also covers sandboxed renderer processes which
// cannot be opened individually. Never request access to process memory.
func resourceSample() (map[string]any, error) {
	var buf []byte
	var used uint32
	for size := uint32(1 << 20); ; {
		if size > 64<<20 {
			return nil, errors.New("process snapshot exceeds 64 MiB")
		}
		buf = make([]byte, size)
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, &used)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			return nil, err
		}
		size = max(size*2, used)
	}
	pilots := []processStats{}
	details := []processStats{}
	var idePrivate, ideHandles uint64
	count := 0
	for offset := uint32(0); ; {
		if used > uint32(len(buf)) || used-offset < uint32(unsafe.Sizeof(windows.SYSTEM_PROCESS_INFORMATION{})) {
			return nil, errors.New("incomplete process snapshot")
		}
		p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(&buf[offset]))
		name := p.ImageName.String()
		switch {
		case strings.EqualFold(name, "微信开发者工具.exe"):
			details = append(details, processStats{uint32(p.UniqueProcessID), uint64(p.PrivatePageCount) / 1024, uint64(p.WorkingSetSize) / 1024, p.HandleCount})
			count++
			idePrivate += uint64(p.PrivatePageCount)
			ideHandles += uint64(p.HandleCount)
		case strings.EqualFold(name, "minipilot.exe") && p.UniqueProcessID != uintptr(os.Getpid()):
			pilots = append(pilots, processStats{uint32(p.UniqueProcessID), uint64(p.PrivatePageCount) / 1024, uint64(p.WorkingSetSize) / 1024, p.HandleCount})
		}
		if p.NextEntryOffset == 0 {
			break
		}
		if p.NextEntryOffset > used-offset {
			return nil, errors.New("invalid process snapshot offset")
		}
		offset += p.NextEntryOffset
	}
	return map[string]any{"time": time.Now().UTC(), "ide": map[string]any{"processes": count, "privateKiB": idePrivate / 1024, "handles": ideHandles}, "minipilot": pilots, "ideProcesses": details}, nil
}
func Print(detail bool, emit func(any)) error {
	v, err := resourceSample()
	if err == nil {
		if !detail {
			delete(v, "ideProcesses")
		}
		emit(v)
	}
	return err
}
