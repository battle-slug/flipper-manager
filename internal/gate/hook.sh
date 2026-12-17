#!/bin/sh
# Git runs this before a commit, on a commit message and before a push. The name
# of the file says which. "gate install" puts copies of it next to the program.
# The links in .githooks are for those who have not run that yet.
#
# The checks of the branch in this folder run, if it has any. Otherwise, such as
# on a branch for web pages, the installed ones do.
if [ -d cmd/gate ]; then
	exec go run ./cmd/gate "${0##*/}" "$@"
fi
exec "${0%/*}/gate" "${0##*/}" "$@"
