// Package courier delivers the results of every run, whether the run succeeded or failed: it saves
// them to the output bucket and tells the people and systems the request names.
//
// The controller makes one [Courier] for a run ([NewCourier]), adds to it the run's database and
// each output file as they are made, and at the end calls [Courier.PersistToBucket] and
// [Courier.Notification]. A module run on its own uses [Component] instead, which does the same.
//
// # Saving each run
//
// PersistToBucket saves everything the run used and produced to the Output bucket
// (FCBH_DATASET_IO_BUCKET):
//
//   - the request file
//   - the log (FCBH_DATASET_LOG_FILE)
//   - the run's SQLite database
//   - every report and data file the run produced
//   - its start time, its duration, and the error if it failed
//
// Each run is stored under {username}/{dataset}/{component}/{run}/, where component is arti for
// a full run, or the module's name when it runs on its own, and run is a five-digit number one
// higher than the dataset's last run, so that no run overwrites another. The run's view page
// lists these files.
//
// A newly trained model is saved to the Models bucket by [Courier.PersistModel] in the same way,
// as soon as training ends, with the next run number under its model base and dataset name.
// Later steps of the same run, and later runs, use the latest model.
//
// # Notifications
//
// The request's notify_ok and notify_err lists say who is told when a run succeeds or fails.
// Each entry can be:
//
//   - an email address. The email links to the compare report, if the run made one, and to the
//     page of all the run's files, on the customer's view page (ARTI_VIEW_URL), where the reader
//     signs in. It has no attachments. A failure email also has the error.
//   - ntfy/{topic}: a push notification through ntfy.sh.
//   - sqs/{queue}: a JSON message on an Amazon SQS queue, for a system that submits jobs to Arti
//     automatically.
//
// Email is sent through the SMTP server named in the job's secrets (see package secret). If a
// run takes much longer than expected for the steps it was asked to do, the email addresses in
// notify_err are told that it is still running ([LongRunNotify]).
//
// A failure to save or to notify is logged, but does not change the run's result.
//
// # Tests
//
// Under go test, nothing is saved or sent, unless [IsCourierTest] is set, so that tests of other
// packages do not write to the buckets or send messages.
package courier
