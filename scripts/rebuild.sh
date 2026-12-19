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

failed=0
for dir in "$@"; do
	echo "== $dir"
	if ! (cd "$dir" && docker compose build --pull && docker compose up -d); then
		echo "!! $dir: opnieuw bouwen mislukt" >&2
		failed=1
	fi
done
# Old images are left behind by every build; without this the disk fills up.
docker image prune -f
exit $failed
