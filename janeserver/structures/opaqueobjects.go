// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package structures

type OpaqueObject struct {
	Value            string `json:"value" bson:"value"`
	Type             string `json:"type" bson:"type"`
	ShortDescription string `json:"shortdescription" bson:"shortdescription"`
	LongDescription  string `json:"longdescription" bson:"longdescription"`
}
