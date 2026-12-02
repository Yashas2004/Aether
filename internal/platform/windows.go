//go:build windows

package platform

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                      = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode            = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode            = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procGetLogicalDrives          = kernel32.NewProc("GetLogicalDrives")
	procGetDiskFreeSpaceExW       = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetDriveTypeW             = kernel32.NewProc("GetDriveTypeW")
	procGlobalMemoryStatusEx      = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64            = kernel32.NewProc("GetTickCount64")
	procCreateToolhelp32Snap      = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW           = kernel32.NewProc("Process32FirstW")
	procProcess32NextW            = kernel32.NewProc("Process32NextW")
	procCloseHandle               = kernel32.NewProc("CloseHandle")
)

const (
	enableProcessedInput            = 0x0001
	enableLineInput                 = 0x0002
	enableEchoInput                 = 0x0004
	enableVirtualTerminalInput      = 0x0200
	enableVirtualTerminalProcessing = 0x0004
	th32csSnapProcess               = 0x00000002
	maxPath                         = 260
)

type coord struct {
	X int16
	Y int16
}

type smallRect struct {
	Left   int16
	Top    int16
	Right  int16
	Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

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

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type processEntry32W struct {
	Size              uint32
	Usage             uint32
	ProcessID         uint32
	DefaultHeapID     uintptr
	ModuleID          uint32
	Threads           uint32
	ParentProcessID   uint32
	PriClassBase      int32
	Flags             uint32
	ExeFile           [maxPath]uint16
}

// EnableANSI turns on ANSI escape sequence processing for Windows consoles.
// Returns true if stdout is an interactive console.
func EnableANSI() bool {
	outOK := enableVTForHandle(os.Stdout.Fd())
	enableVTForHandle(os.Stderr.Fd())
	return outOK
}

func enableVTForHandle(fd uintptr) bool {
	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(fd, uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		return false
	}
	_, _, _ = procSetConsoleMode.Call(fd, uintptr(mode|enableVirtualTerminalProcessing))
	return true
}

// IsTerminal reports whether the given file is attached to a Windows console.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(f.Fd(), uintptr(unsafe.Pointer(&mode)))
	return r1 != 0
}

// EnableRawMode switches stdin to raw VT input mode and returns a restore callback.