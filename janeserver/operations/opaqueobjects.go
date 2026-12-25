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

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func CountOpaqueOjects() int64 {
	return datalayer.Count("opaqueobjects")
}

func AddOpaqueObject(h structures.OpaqueObject) (string, error) {
	options := options.Update().SetUpsert(true)
	filter := bson.D{{"value", h.Value}}
	update := bson.D{{"$set", h}}

	_, dberr := datalayer.DB.Collection("opaqueobjects").UpdateOne(context.TODO(), filter, update, options)

	msg := fmt.Sprintf("%s,%s", h.Type, h.ShortDescription)
	logging.MakeLogEntry("IM", "add", h.Value, "object", msg)
	return h.Value, dberr

}

func UpdateOpaqueObject(replacement structures.OpaqueObject) (string, error) {
	return AddOpaqueObject(replacement)
}

func DeleteOpaqueObject(v string) error {
	filter := bson.D{{"value", v}}
	deleteresult, err := datalayer.DB.Collection("opaqueobjects").DeleteOne(context.TODO(), filter)

	if err != nil {
		return err
	} else if deleteresult.DeletedCount != 1 {
		return ErrorItemNotDeleted
	} else {
		logging.MakeLogEntry("IM", "delete", v, "object", "")
		return nil
	}
}

func GetOpaqueObjects() ([]structures.OpaqueObject, error) {
	var elems []structures.OpaqueObject

	filter := bson.D{{}} // Get all
	dbcursor, err := datalayer.DB.Collection("opaqueobjects").Find(context.TODO(), filter)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &elems)

	return elems, dbcursorerror
}

// GetOpaqueObjectByValue returns a single opaque object or error
func GetOpaqueObjectByValue(v string) (structures.OpaqueObject, error) {
	var elem structures.OpaqueObject

	// discard the cursor, it will be an empty entry if nothing exists
	filter := bson.D{{"value", v}}
	dbcursorerror := datalayer.DB.Collection("opaqueobjects").FindOne(context.TODO(), filter).Decode(&elem)

	if elem.Value == "" {
		return structures.OpaqueObject{}, ErrorItemNotFound
	} else {
		return elem, dbcursorerror
	}
}
