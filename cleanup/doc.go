// Package cleanup removes old files from a long-running server's download folders. Only
// queue_server uses it; serverless jobs empty their data folder before and after each run.
//
// Deprecated: this is legacy code, no longer maintained.
package cleanup
