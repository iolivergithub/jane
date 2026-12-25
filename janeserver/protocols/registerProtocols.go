// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package protocols

import (
	"a10/operations"

	"a10/protocols/a10httprestv2"
	"a10/protocols/netconfprotocol"
	"a10/protocols/nullprotocol"
	"a10/protocols/ratsdprotocol"
	"a10/protocols/testcontainerprotocol"
)

func RegisterProtocols() {
	operations.AddProtocol(a10httprestv2.Registration())
	operations.AddProtocol(nullprotocol.Registration())
	operations.AddProtocol(netconfprotocol.Registration())
	operations.AddProtocol(testcontainerprotocol.Registration())
	operations.AddProtocol(ratsdprotocol.Registration())

}
