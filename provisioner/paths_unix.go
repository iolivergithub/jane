// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

//go:build !windows

package main

func defaultIDFile() string { return "/etc/opt/jane/janeelementid" }
