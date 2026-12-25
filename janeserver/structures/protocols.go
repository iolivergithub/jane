// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package structures

// This is the type of the protocol functions
//
// In useage it takes the element, policy, session and a "json" structure of parameters
// Return is "json" and a string containing any error messages
type ProtocolCall func(Element, Endpoint, Intent, Session, map[string]interface{}) (map[string]interface{}, map[string]interface{}, string)

type Protocol struct {
	Name         string
	Description  string
	CallFunction ProtocolCall
	Intents      []string
}
