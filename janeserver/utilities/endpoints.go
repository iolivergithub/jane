// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package utilities

import (
	"a10/structures"
)

func SelectEndpoint(e structures.Element, epn string) (structures.Endpoint, bool) {

	eps := e.Endpoints
	ep, ok := eps[epn]

	return ep, ok
}
