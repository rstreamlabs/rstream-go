// See LICENSE file in the project root for license information.

// Package controlplane provides an HTTP client for the rstream Control plane API.
//
// Use [NewClient] to query workspaces and projects. [Client.ResolveProjectByEndpoint]
// looks up a project by its endpoint. The project endpoint identifies the
// project, while a tunnel name identifies a service within it.
package controlplane
