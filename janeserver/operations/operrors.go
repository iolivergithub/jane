// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package operations

import (
	"errors"
)

var (
	ErrorItemIDIncluded = errors.New("ItemID included")
	ErrorDatabaseError  = errors.New("Database Error")

	ErrorItemNotUpdated = errors.New("Item not updated")
	ErrorItemNotFound   = errors.New("Item not found")
	ErrorItemNotDeleted = errors.New("Element not deleted")

	// element relationships (#118)
	ErrorRelationshipType     = errors.New("invalid relationship type")
	ErrorRelationshipSelf     = errors.New("an element cannot be related to itself")
	ErrorRelationshipExists   = errors.New("relationship already exists")
	ErrorRelationshipNotFound = errors.New("relationship not found")
)
