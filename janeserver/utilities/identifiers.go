// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package utilities

import (
	"github.com/google/uuid"
)

func MakeID() string {
	return uuid.New().String()
}
