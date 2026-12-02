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
func EnableRawMode() (func(), bool) {
	fd := os.Stdin.Fd()
	var orig uint32
	r1, _, _ := procGetConsoleMode.Call(fd, uintptr(unsafe.Pointer(&orig)))
	if r1 == 0 {
		return func() {}, false
	}
	raw := (orig &^ (enableLineInput | enableEchoInput | enableProcessedInput)) | enableVirtualTerminalInput
	r2, _, _ := procSetConsoleMode.Call(fd, uintptr(raw))
	if r2 == 0 {
		return func() {}, false
	}
	return func() {
		_, _, _ = procSetConsoleMode.Call(fd, uintptr(orig))
	}, true
}

// TerminalWidth returns the current console column width, defaulting to 80.
func TerminalWidth() int {
	var info consoleScreenBufferInfo
	r1, _, _ := procGetConsoleScreenBufferInfo.Call(os.Stdout.Fd(), uintptr(unsafe.Pointer(&info)))
	if r1 == 0 {
		return 80
	}
	w := int(info.Window.Right-info.Window.Left) + 1
	if w <= 0 {
		return 80
	}
	return w
}

// GetDisks returns space usage for all active Windows drive letters.
func GetDisks() ([]DiskInfo, error) {
	r1, _, err := procGetLogicalDrives.Call()
	if r1 == 0 {
		return nil, fmt.Errorf("GetLogicalDrives failed: %w", err)
	}
	mask := uint32(r1)
	var disks []DiskInfo
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		drive := fmt.Sprintf("%c:\\", 'A'+i)
		ptr, err := syscall.UTF16PtrFromString(drive)
		if err != nil {
			continue
		}
		driveTypeCode, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(ptr)))
		var freeBytesAvail, totalBytes, totalFreeBytes uint64
		ok, _, _ := procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(ptr)),
			uintptr(unsafe.Pointer(&freeBytesAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFreeBytes)),
		)
		if ok == 0 {
			continue
		}
		disks = append(disks, DiskInfo{
			Mount:     drive,
			Type:      driveTypeName(uint32(driveTypeCode)),
			Total:     totalBytes,
			Free:      totalFreeBytes,
			Available: freeBytesAvail,
		})
	}
	return disks, nil
}

func driveTypeName(code uint32) string {
	switch code {
	case 2:
		return "Removable"
	case 3:
		return "Fixed"
	case 4:
		return "Network"
	case 5:
		return "CD-ROM"
	case 6:
		return "RAM"
	default:
		return "Unknown"
	}
}

// GetMemoryAndUptime returns physical RAM stats and system uptime.
func GetMemoryAndUptime() (MemoryInfo, error) {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	r1, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if r1 == 0 {
		return MemoryInfo{}, fmt.Errorf("GlobalMemoryStatusEx failed: %w", err)
	}
	ticks, _, _ := procGetTickCount64.Call()
	return MemoryInfo{
		TotalPhys: ms.TotalPhys,
		AvailPhys: ms.AvailPhys,
		UsedPct:   ms.MemoryLoad,
		Uptime:    time.Duration(uint64(ticks)) * time.Millisecond,
	}, nil
}

// ListProcesses returns a snapshot of running Windows processes.
func ListProcesses() ([]ProcessInfo, error) {
	snap, _, err := procCreateToolhelp32Snap.Call(th32csSnapProcess, 0)
	if snap == ^uintptr(0) || snap == 0 {
		return nil, fmt.Errorf("CreateToolhelp32Snapshot failed: %w", err)
	}
	defer procCloseHandle.Call(snap)

	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))

	r1, _, err := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	if r1 == 0 {
		return nil, fmt.Errorf("Process32FirstW failed: %w", err)
	}

	var list []ProcessInfo
	for {
		list = append(list, ProcessInfo{
			PID:     entry.ProcessID,
			PPID:    entry.ParentProcessID,
			Threads: entry.Threads,
			Name:    syscall.UTF16ToString(entry.ExeFile[:]),
		})
		entry.Size = uint32(unsafe.Sizeof(entry))
		r1, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
		if r1 == 0 {
			break
		}
	}
	return list, nil
}
