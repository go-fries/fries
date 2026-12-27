//go:build tools
// +build tools

package tools

import (
	_ "github.com/bufbuild/buf/cmd/buf"
	_ "github.com/flc1125/go-build-tools/cmd/crosslink"
	_ "github.com/flc1125/go-build-tools/cmd/multimod"
	_ "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
	_ "github.com/wadey/gocovmerge"
	_ "golang.org/x/exp/cmd/gorelease"
)
