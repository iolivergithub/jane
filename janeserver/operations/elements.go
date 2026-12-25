// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

// This package contains the operations for managing elements in a system
// It provides
package operations

import (
	"context"
	"fmt"

	"a10/datalayer"
	"a10/logging"
	"a10/structures"
	"a10/utilities"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func CountElements() int64 {
	return datalayer.Count("elements")
}

// AddElement is a function that takes and element structure that has a BLANK Itemid field (empty string) and stores that
// element in some database
// Successful storage returns the itemid for that element and a nil error.
// An error is returned if an item id is given as part of the input structure.
func AddElement(e structures.Element) (string, error) {
	if e.ItemID != "" {
		return "", ErrorItemIDIncluded
	} else {
		e.ItemID = utilities.MakeID()
		e.RecordHistory = recordInformationCreation()
		e.Relationships = nil // only the relationship operations add them (#118)
		// only SetAttestationProfile adds profiles and sets the default (#128)
		e.AttestationProfiles = nil
		e.DefaultAttestationProfile = ""
		fmt.Printf("New element %v\n", e)
		_, dberr := datalayer.DB.Collection("elements").InsertOne(context.TODO(), e)
		logging.MakeLogEntry("IM", "add", e.ItemID, "element", "")

		return e.ItemID, dberr
	}
}

// UpdateElement requires the complete structure, that is, it replaces the structure with the given itemid.
// The element's relationships are kept as stored, whatever the replacement
// carries: they are changed only by the relationship operations (#118), so
// that e.g. jp update does not wipe them. The same holds for the attestation
// profiles and the default profile, changed only by SetAttestationProfile (#128).
func UpdateElement(replacement structures.Element) error {
	replacement.RecordHistory = recordInformationUpdate(replacement.RecordHistory)
	replacement.Relationships = nil
	replacement.AttestationProfiles = nil
	replacement.DefaultAttestationProfile = ""
	if stored, err := GetElementByItemID(replacement.ItemID); err == nil {
		replacement.Relationships = stored.Relationships
		replacement.AttestationProfiles = stored.AttestationProfiles
		replacement.DefaultAttestationProfile = stored.DefaultAttestationProfile
	}
	filter := bson.D{{"itemid", replacement.ItemID}}
	updateresult, err := datalayer.DB.Collection("elements").ReplaceOne(context.TODO(), filter, replacement)

	if err != nil {
		return err
	} else if updateresult.MatchedCount != 1 || updateresult.ModifiedCount != 1 {
		return ErrorItemNotUpdated
	} else {
		logging.MakeLogEntry("IM", "update", replacement.ItemID, "element", "")
		return nil
	}
}

// DeleteElement takes an itemid as input
func DeleteElement(itemid string) error {
	filter := bson.D{{"itemid", itemid}}

	deleteresult, err := datalayer.DB.Collection("elements").DeleteOne(context.TODO(), filter)

	if err != nil {
		return err
	} else if deleteresult.DeletedCount != 1 {
		return ErrorItemNotDeleted
	} else {
		logging.MakeLogEntry("IM", "delete", itemid, "element", "")
		return nil
	}

}

// GetElements returns a map of itemids in the ID structure. If this structure is an empty map then no elements exist in the database.
func GetElements() ([]structures.ID, error) {
	var elems []structures.ID

	filter := bson.D{{}} // Get all
	options := options.Find().SetProjection(bson.D{{"itemid", 1}}).SetSort(bson.D{{"name", 1}})
	dbcursor, err := datalayer.DB.Collection("elements").Find(context.TODO(), filter, options)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &elems)

	return elems, dbcursorerror
}

// GetElements returns a map of itemids in the ID structure. If this structure is an empty map then no elements exist in the database.
func GetElementsSummary() ([]structures.ElementSummary, error) {
	var elems []structures.ElementSummary

	filter := bson.D{{}} // Get all
	options := options.Find().SetProjection(bson.D{{"itemid", 1}, {"name", 1}, {"endpoints", 1}}).SetSort(bson.D{{"name", 1}})
	dbcursor, err := datalayer.DB.Collection("elements").Find(context.TODO(), filter, options)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &elems)

	return elems, dbcursorerror
}

// GetElementsAll returns a map of every element. If this structure is an empty map then no elements exist in the database.
// This is only meant to be used sparingly, eg: when quering the UI to reduce load on the database
func GetElementsAll() ([]structures.Element, error) {
	var elems []structures.Element

	filter := bson.D{{}} // Get all
	options := options.Find().SetSort(bson.D{{"name", 1}})
	dbcursor, err := datalayer.DB.Collection("elements").Find(context.TODO(), filter, options)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &elems)

	return elems, dbcursorerror
}

// GetElementByItemID returns a single element or error
func GetElementByItemID(itemid string) (structures.Element, error) {
	var elem structures.Element

	// discard the cursor, it will be an empty entry if nothing exists
	filter := bson.D{{"itemid", itemid}}
	dbcursorerror := datalayer.DB.Collection("elements").FindOne(context.TODO(), filter).Decode(&elem)

	if elem.ItemID == "" {
		return structures.Element{}, ErrorItemNotFound
	} else {
		return elem, dbcursorerror
	}
}

// GetElementByName returns all elements with the given name or an empty list.
func GetElementsByName(name string) ([]structures.Element, error) {
	var elems []structures.Element

	// discard the error, the dbcursor.All will deal with that case
	filter := bson.D{{"name", name}}
	dbcursor, err := datalayer.DB.Collection("elements").Find(context.TODO(), filter)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &elems)

	return elems, dbcursorerror
}

// GetElementByName returns all elements with the given name or an empty list.
func GetElementsByTag(tag string) ([]structures.Element, error) {
	var elems []structures.Element

	// discard the error, the dbcursor.All will deal with that case
	// not sure how this works, but if tags is an array then this
	// should perform the equivalent of   tag in tags
	// ie: set inclusion.....let's see

	filter := bson.D{{"tags", tag}}
	dbcursor, err := datalayer.DB.Collection("elements").Find(context.TODO(), filter)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &elems)

	return elems, dbcursorerror
}
