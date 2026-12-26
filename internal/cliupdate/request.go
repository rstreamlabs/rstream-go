// See LICENSE file in the project root for license information.

// Package cliupdate carries the CLI's build identity only on its inventory watch.
package cliupdate

import (
	"context"
	"net/http"
	"regexp"
)

type buildKey struct{}

var buildPattern = regexp.MustCompile(`^rstream stable [a-zA-Z0-9.+-]+ [a-z0-9]+ [a-z0-9_]+$`)

func WithBuild(ctx context.Context, agent, channel, version, os, arch string) context.Context {
	build := agent + " " + channel + " " + version + " " + os + " " + arch
	if len(build) > 256 || !buildPattern.MatchString(build) {
		return ctx
	}
	return context.WithValue(ctx, buildKey{}, build)
}

func SetHeader(ctx context.Context, header http.Header) {
	if build, ok := ctx.Value(buildKey{}).(string); ok {
		header.Set("Rstream-CLI-Update", build)
	}
}
