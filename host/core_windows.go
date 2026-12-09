//go:build windows

package main

import (
	"log"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	createNoWindow                  = 0x08000000
	jobObjectLimitKillOnJobClose    = 0x00002000
	jobObjectExtendedLimitInfoClass = 9
)

// Layouts of the Win32 structures used by SetInformationJobObject
// (JOBOBJECT_EXTENDED_LIMIT_INFORMATION); Go's struct padding matches C.
type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobBasicLimitInfo struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobExtendedLimitInfo struct {
	BasicLimitInformation jobBasicLimitInfo
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// init puts the host itself into a kill-on-close job. Children (sing-box)
// inherit membership, so if the host dies for any reason Windows kills them
// too. The job handle is deliberately never closed.
func init() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	createJob := k32.NewProc("CreateJobObjectW")
	setInfo := k32.NewProc("SetInformationJobObject")
	assign := k32.NewProc("AssignProcessToJobObject")

	job, _, err := createJob.Call(0, 0)
	if job == 0 {
		log.Printf("job object: create: %v", err)
		return
	}
	var info jobExtendedLimitInfo
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	r, _, err := setInfo.Call(job, jobObjectExtendedLimitInfoClass,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if r == 0 {
		log.Printf("job object: set info: %v", err)
		return
	}
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		log.Printf("job object: current process: %v", err)
		return
	}
	if r, _, err := assign.Call(job, uintptr(self)); r == 0 {
		// Not fatal: e.g. the host is already in a job that forbids nesting.
		log.Printf("job object: assign: %v", err)
	}
}

// configureChild hides the console window the core would otherwise open.
func configureChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
