// Package logger writes Arti's log, and makes the errors that Arti's functions return.
//
// # The log
//
// Messages are written at five levels: [Panic], [Fatal], [Warn], [Info] and [Debug], plus the
// errors below. FCBH_DATASET_LOG_LEVEL (debug, info or warn; info by default) sets the lowest
// level written. FCBH_DATASET_LOG_FILE names the log file, which package courier saves with each
// run; without it the log goes to standard error. When the log goes to a file, each message is
// also written to standard error, so that it appears in the job's console. [Debug] adds the
// program's memory use to each message.
//
// [Panic] is for tests only. [Fatal] ends the run: in a command line run (runType cli) the program
// exits, and in a job only the current goroutine ends.
//
// # Errors
//
// Arti's functions return a [*Status] for an error, nil when there is none, instead of a Go error:
//
//   - [Error] wraps a Go error, and [ErrorNoErr] makes an error without one. Both take a status
//     code in the style of HTTP (400 for a problem in the request or its files, 500 for a fault
//     in Arti) and the words of the message, and log the error when it is made.
//   - Each Status keeps where it was made (Trace, the Arti source lines that led to it) and the
//     request of the run (from the context), so that the log and the failure email say which
//     request failed and where.
//   - [ExecError] turns what a Python program wrote to standard error into a Status. A Python
//     program that Arti runs calls setup_error_handler in error_handler.py, which writes an
//     uncaught exception as a JSON Status. Other text on standard error is logged as a warning.
package logger
