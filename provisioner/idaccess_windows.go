// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

//go:build windows

package main

// dirWritable is not checked on Windows: jp runs as Administrator there, and
// access is decided by ACLs that a simple check would not reflect.
func dirWritable(dir string) error { return nil }
