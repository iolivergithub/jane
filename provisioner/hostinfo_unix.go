// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

//go:build !windows

package main

import (
	"fmt"
	"os"

	"github.com/iolivergithub/jane/lib/machineid"
	"golang.org/x/sys/unix"
)

// collectHostInfo gathers the host section of the element. OS is built from
// uname as sysname-release-machine, close to Python's platform.platform()
// but without the libc suffix.
func collectHostInfo() (HostInfo, error) {
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		return HostInfo{}, err
	}
	h, err := os.Hostname()
	if err != nil {
		return HostInfo{}, err
	}
	// no machine ID is not an error: the element gets none (#144)
	mid, err := machineid.Get()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Warning: no machine ID, the element gets none:", err)
	}
	machine := unix.ByteSliceToString(u.Machine[:])
	return HostInfo{
		OS:        unix.ByteSliceToString(u.Sysname[:]) + "-" + unix.ByteSliceToString(u.Release[:]) + "-" + machine,
		Arch:      machine,
		Hostname:  h,
		MachineID: mid,
	}, nil
}
