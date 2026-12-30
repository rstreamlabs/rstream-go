// See LICENSE file in the project root for license information.

// Package webtty provides remote terminals and command execution for Go
// applications using rstream WebTTY.
//
// Use [RunClient] for an interactive terminal or [CaptureCommand] to collect
// stdout, stderr and the exit status of a remote process. A nil ExitCode in
// [CommandResult] means the caller has no confirmed result. Check the remote
// state before retrying a command that may have taken effect.
//
// [NewWebTTYHandler] configures the server. Processes run with the permissions
// of the execution account on the remote host.
package webtty
