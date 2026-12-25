// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package operations

import (
	"context"

	"a10/datalayer"
	"a10/structures"
	"a10/utilities"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func CountLogEntries() int64 {
	return datalayer.Count("log")
}

func GetLogEntries(maximumAmount int64) ([]structures.LogEntry, error) {
	var logentries []structures.LogEntry

	filter := bson.D{{}} // Get all

	options := options.Find().SetSort(bson.D{{"timestamp", -1}}).SetLimit(maximumAmount)
	dbcursor, err := datalayer.DB.Collection("log").Find(context.TODO(), filter, options)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &logentries)

	return logentries, dbcursorerror
}

func GetLogEntriesSince(duration string) ([]structures.LogEntry, error) {
	var logentries []structures.LogEntry

	ts := utilities.TimeStampHoursAgo(duration)
	//fmt.Printf("Duration is %v, ts is %v\n", duration, ts)

	filter := bson.D{{"timestamp", bson.D{{"$gt", ts}}}} // Get all since given point in time

	options := options.Find().SetSort(bson.D{{"timestamp", -1}})

	dbcursor, err := datalayer.DB.Collection("log").Find(context.TODO(), filter, options)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &logentries)

	return logentries, dbcursorerror
}

// GetLogEntriesForChannelSince returns the log entries of one channel (e.g. "EAT") made after
// since, newest first. Used by the EAT service's summary page.
func GetLogEntriesForChannelSince(channel string, since structures.Timestamp) ([]structures.LogEntry, error) {
	var logentries []structures.LogEntry

	filter := bson.D{{"channel", channel}, {"timestamp", bson.D{{"$gt", since}}}}
	options := options.Find().SetSort(bson.D{{"timestamp", -1}})

	dbcursor, err := datalayer.DB.Collection("log").Find(context.TODO(), filter, options)
	if err != nil { // a nil cursor would panic below (#166)
		return nil, err
	}
	dbcursorerror := dbcursor.All(context.TODO(), &logentries)

	return logentries, dbcursorerror
}
