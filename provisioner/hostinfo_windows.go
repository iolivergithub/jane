// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

//go:build windows

package main

import (
	"fmt"
	"os"

	"github.com/iolivergithub/jane/lib/machineid"
	"golang.org/x/sys/windows/registry"
)

// collectHostInfo gathers the host section of the element on Windows. OS is
// Windows-<major>.<minor>.<build>, Arch is the processor architecture as
// Python's platform.machine() reports it (e.g. AMD64), and the machine ID is
// the MachineGuid Windows assigns at installation.
func collectHostInfo() (HostInfo, error) {
	h, err := os.Hostname()
	if err != nil {
		return HostInfo{}, err
	}

	// no machine ID is not an error: the element gets none (#144)
	mid, err := machineid.Get() // MachineGuid
	if err != nil {
		fmt.Fprintln(os.Stderr, "Warning: no machine ID, the element gets none:", err)
	}

	osName := "Windows"
	if cv, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
		major, _, err1 := cv.GetIntegerValue("CurrentMajorVersionNumber")
		minor, _, err2 := cv.GetIntegerValue("CurrentMinorVersionNumber")
		build, _, err3 := cv.GetStringValue("CurrentBuild")
		if err1 == nil && err2 == nil && err3 == nil {
			osName = fmt.Sprintf("Windows-%d.%d.%s", major, minor, build)
		}
		cv.Close()
	}

	arch := os.Getenv("PROCESSOR_ARCHITEW6432") // set for 32-bit processes on 64-bit Windows
	if arch == "" {
		arch = os.Getenv("PROCESSOR_ARCHITECTURE")
	}

	return HostInfo{OS: osName, Arch: arch, Hostname: h, MachineID: mid}, nil
}
