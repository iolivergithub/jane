// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package restapi

import (
	"fmt"
)

type restErrorMessage struct {
	ErrorMessage string `json:"error" bson:"error"`
}

func MakeRESTErrorMessage(e error) restErrorMessage {
	return restErrorMessage{fmt.Sprintf("%v", e.Error())}
}
