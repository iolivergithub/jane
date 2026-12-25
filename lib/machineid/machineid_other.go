// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

//go:build !windows && !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package machineid

func get() (string, error) {
	return firstLineOf("/etc/machine-id", "/var/lib/dbus/machine-id", "/etc/hostid")
}
