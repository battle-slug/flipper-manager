#!/bin/sh
# Git runs this before a commit, on a commit message and before a push. The name
# of the file says which. "gate install" puts copies of it next to the program.
# The links in .githooks are for those who have not run that yet.
#
# The checks of the branch in this folder run, if it has any. Otherwise, such as
# on a branch for web pages, the installed ones do.
#
# Git programs with a window often leave out where Homebrew and Go put programs.
PATH=$PATH:/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin
if [ -f cmd/gate/main.go ]; then
	# The user's own settings for Go must not change what runs. An empty GOFLAGS
	# would let in the one that "go env -w" saved.
	exec env GOFLAGS=-mod=readonly GOWORK=off go run ./cmd/gate "${0##*/}" "$@"
fi
exec "${0%/*}/gate" "${0##*/}" "$@"
