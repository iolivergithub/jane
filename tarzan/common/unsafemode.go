// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package utilities

var unsafemode bool = false

func SetUnsafeMode() {
	unsafemode = true
}

func IsUnsafe() bool {
	return unsafemode
}
