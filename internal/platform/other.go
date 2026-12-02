//go:build !windows

package platform

import (
	"os"
	"time"
)

// DiskInfo holds capacity metrics for a mounted drive or filesystem.
type DiskInfo struct {
	Mount     string
	Type      string
	Total     uint64
	Free      uint64
	Available uint64
}

// MemoryInfo holds physical memory metrics and system uptime.
type MemoryInfo struct {
	TotalPhys uint64
	AvailPhys uint64
	UsedPct   uint32
	Uptime    time.Duration
}

// ProcessInfo represents a running OS process.
type ProcessInfo struct {
	PID     uint32
	PPID    uint32
	Threads uint32
	Name    string
}

// EnableANSI returns true on POSIX platforms where ANSI is typically native.
func EnableANSI() bool {
	return IsTerminal(os.Stdout)
}

// IsTerminal reports whether the file is a character device.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// EnableRawMode is a no-op stub on non-Windows fallback builds.
func EnableRawMode() (func(), bool) {
	return func() {}, false
}

// TerminalWidth returns a default column width on non-Windows fallback builds.
func TerminalWidth() int {
	return 80
}

// GetDisks is unsupported on non-Windows fallback.
func GetDisks() ([]DiskInfo, error) {
	return nil, nil
}

// GetMemoryAndUptime returns basic defaults on non-Windows fallback.
func GetMemoryAndUptime() (MemoryInfo, error) {
	return MemoryInfo{}, nil
}

// ListProcesses returns an empty list on non-Windows fallback.
func ListProcesses() ([]ProcessInfo, error) {
	return nil, nil
}
