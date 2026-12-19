#!/bin/sh
# Rebuilds Docker apps with the newest base images, so updates of Go,
# Python, Node and the Linux packages in the images arrive without a code
# change. The daily vulnerability check cannot see those.
#
# Run it weekly from the DSM task planner, as root, with the folders of the
# apps (each with its compose file) as arguments:
#   /volume1/docker/notities/scripts/rebuild.sh /volume1/docker/notities /volume1/docker/move
#
# The code of the apps stays as it is: this does not run git pull. A failing
# app does not stop the others; the exit status says whether all worked, so
# the task planner can send an e-mail when one failed.

# The task planner starts with a short PATH; Container Manager puts docker here.
PATH=/usr/local/bin:/usr/bin:/bin:$PATH

# build_app rebuilds and restarts the app in folder $1. It passes the commit
# the way qpcr-assay-check's scripts/build_gui.sh does, so its records name the
# commit (and whether src/ had local changes); other apps ignore the variables.
build_app() {
	commit=$(git -C "$1" rev-parse HEAD 2>/dev/null) || commit=unknown
	dirty=unknown
	if [ "$commit" != unknown ]; then
		dirty=no
		if [ -n "$(git -C "$1" status --porcelain --untracked-files=no -- src 2>/dev/null)" ]; then
			dirty=yes
		fi
	fi
	(cd "$1" && QAC_GIT_COMMIT=$commit QAC_GIT_DIRTY=$dirty docker compose build --pull &&
		docker compose up -d)
}

failed=0
for dir in "$@"; do
	echo "== $dir"
	if ! build_app "$dir"; then
		echo "!! $dir: opnieuw bouwen mislukt" >&2
		failed=1
	fi
done
# Old images are left behind by every build; without this the disk fills up.
docker image prune -f
exit $failed
