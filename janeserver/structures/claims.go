// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package structures

type Claim struct {
	ItemID   string                 `json:"itemid" bson:"itemid"`
	BodyType string                 `json:"bodytype" bson:"bodytype"`
	Header   ClaimHeader            `json:"header" bson:"header"`
	Body     map[string]interface{} `json:"body" bson:"body"`
	Footer   ClaimFooter            `json:"footer" bson:"footer"`
}

type ClaimHeader struct {
	Element              Element                `json:"element" bson:"element"`
	Intent               Intent                 `json:"intent" bson:"intent"`
	EndpointName         string                 `json:"endpointname" bson:"endpointname"`
	Endpoint             Endpoint               `json:"endpoint" bson:"endpoint"`
	Session              Session                `json:"session" bson:"session"`
	Timing               Timing                 `json:"timing" bson:"timing"`
	AdditionalParameters map[string]interface{} `json:"aps" bson:"aps"`
	CallParameters       map[string]interface{} `json:"cps" bson:"cps"`
}

type Timing struct {
	Requested Timestamp `json:"requested" bson:"requested"`
	Received  Timestamp `json:"received" bson:"received"`
}

type ClaimFooter struct {
	Kid       string `json:"kid" bson:"kid"`
	Alg       string `json:"alg" bson:"alg"`
	Hash      []byte `json:"hash" bson:"hash"`
	Signature []byte `json:"signature" bson:"signature"`
}

const CLAIMERROR = "*ERROR"
