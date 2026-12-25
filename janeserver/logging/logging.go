// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package logging

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"a10/configuration"
	"a10/datalayer"
	"a10/structures"
	"a10/utilities"
)

func MakeLogEntry(ch string, op string, itemid string, itemtype string, message string) {

	logentry := structures.LogEntry{utilities.MakeID(), utilities.MakeTimestamp(), ch, op, itemid, itemtype, message, []byte{}}

	if digest, err := utilities.MakeSHA256(logentry); err != nil {
		log.Printf("WARNING: Encoding log entry failed with %v. Entry not made.", err.Error())
	} else {
		logentry.Hash = digest

		// these can be run in parallel. We don't care about return results
		var wg sync.WaitGroup

		wg.Add(3)

		go writeToDB(&wg, logentry)
		go writeToMessaging(&wg, logentry)
		go writeToLogfile(&wg, logentry)

		wg.Wait()
	}

}

// dbTimeout bounds how long a log entry waits for MongoDB, so a slow or hung
// database delays Jane's operations by at most this much per entry (#65).
const dbTimeout = 5 * time.Second

// Failures are printed to stderr (the journal under systemd), not logged
// through MakeLogEntry, which would recurse.

func writeToDB(wgrp *sync.WaitGroup, l structures.LogEntry) {
	defer wgrp.Done()

	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	if _, err := datalayer.DB.Collection("log").InsertOne(ctx, l); err != nil {
		log.Printf("JANE: log entry %s not written to database: %v", l.ItemID, err)
	}
}

func writeToMessaging(wgrp *sync.WaitGroup, l structures.LogEntry) {
	defer wgrp.Done()

	ch := fmt.Sprintf("AS/%s", l.Channel)
	t := datalayer.MESSAGING.Publish(ch, 0, false, makeCSVText(l))
	// QoS 0: Wait only covers handing the message to the client, so it is quick.
	if t.WaitTimeout(dbTimeout) && t.Error() != nil {
		log.Printf("JANE: log entry %s not published to MQTT: %v", l.ItemID, t.Error())
	}
}

func writeToLogfile(wgrp *sync.WaitGroup, l structures.LogEntry) {
	defer wgrp.Done()

	// Opened for each entry so that log rotation works; created 0640 (#65, #78).
	f, err := os.OpenFile(configuration.ConfigData.Logging.LogFileLocation,
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0640)
	if err != nil {
		log.Printf("JANE: log entry %s not written: cannot open log file %s: %v", l.ItemID, configuration.ConfigData.Logging.LogFileLocation, err)
		return
	}
	defer f.Close()

	if _, err := f.WriteString(makeCSVText(l)); err != nil {
		log.Printf("JANE: log entry %s not written to log file %s: %v", l.ItemID, configuration.ConfigData.Logging.LogFileLocation, err)
	}
}

func makeCSVText(l structures.LogEntry) string {
	return fmt.Sprintf("%s,%v,%s,%s,%s,%s,%q\n", l.ItemID, l.Timestamp, l.Channel, l.Operation, l.RefID, l.RefType, l.Message)
}
