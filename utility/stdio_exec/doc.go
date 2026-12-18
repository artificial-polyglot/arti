// Package stdio_exec runs the Python programs that do Arti's machine learning, and talks to them
// through their standard input and output.
//
// Arti is written in Go, but the models are run in Python (PyTorch). There are two ways to run a
// Python program:
//
//   - [NewStdioExec] starts a program that stays running, so that a model is loaded once and
//     then used many times. [StdioExec.Process] writes one line of input, usually JSON, and reads
//     one line back. [StdioExec.Close] ends the program. mms_align, chapter_align, qa_align and
//     uroman work this way.
//   - [RunScriptWithLogging] runs a program to its end, such as wav2vec2 training. Each line it
//     writes to standard output goes into Arti's log as INFO, prefixed "PY:".
//
// In both, what the program writes to standard error is read by logger.ExecError. A Python error
// caught by error_handler.py (in package logger) becomes the error returned to Go, with the
// Python trace; other lines are logged as warnings. If the program dies, the next Process call
// returns its error rather than a bare end of file.
package stdio_exec
