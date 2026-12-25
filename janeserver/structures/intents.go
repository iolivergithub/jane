// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package structures

type Intent struct {
	ItemID      string                 `json:"itemid" bson:"itemid"`
	Name        string                 `json:"name" bson:"name"`
	Description string                 `json:"description" bson:"description"`
	Function    string                 `json:"function" bson:"function"`
	Parameters  map[string]interface{} `json:"parameters" bson:"parameters"`
}
