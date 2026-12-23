#!/bin/sh
# Lays over the read-only system what changes, before it starts. /home and the saved networks are on the data
# partition. The rest of /etc and /var is in memory and begins as the system has it, so nothing is written for it.
#
# At the card's first start this gives the data partition the rest of the card and makes its file system. The mark of a
# first start goes last, so a start that was cut off begins again.
set -eu
own=/run/ytre-card
mkdir -p "$own/start" /run/ytre
udevadm settle --timeout=20 || :
# Every card has the same signature, and another may be connected. So the card is the disk the system was mounted from,
# and its partitions are those the kernel lists under it, never what a name leads to.
while read -r _ _ dev _ at _; do [ "$at" != /sysroot ] || number=$dev; done </proc/self/mountinfo
disk=$(readlink -f "/sys/dev/block/$number/..")
for part in "$disk"/*/partition; do
	name=${part%/partition}
	case $(cat "$part") in
	1) start=/dev/${name##*/} ;;
	4) data=/dev/${name##*/} ;;
	esac
done

make_data() {
	sectors=$(cat "$disk/size")
	from=$(cat "$disk/${data##*/}/start")
	# One sixteenth of the card stays unused, for its controller to spread the writes over.
	to=$(((sectors - sectors / 16) / 8192 * 8192))
	echo "start=$from, size=$((to - from))" | sfdisk --quiet --no-reread --no-tell-kernel -N 4 "/dev/${disk##*/}"
	partx --update --nr 4 "/dev/${disk##*/}"
	udevadm settle --timeout=20 || :
	# Laid out in the 4 MB that cards erase at a time, with room for half a million files.
	mkfs.ext4 -q -F -L data -m 1 -i 65536 -E stride=1024,stripe_width=1024 "$data"
}

mount -t vfat -o ro "$start" "$own/start"
over=
for f in "$own/start"/start-over*; do [ ! -e "$f" ] || over=1; done
if [ -e "$own/start/first-start" ]; then
	make_data
else
	e2fsck -p "$data" || [ $? -lt 4 ] || e2fsck -y "$data" || :
fi
# What was changed is written once every ten seconds. With nodelalloc a file's content goes with its name, so a power
# cut can't leave a name with nothing in it.
open="mount -t ext4 -o noatime,lazytime,commit=10,nodelalloc $data /sysroot/data"
# A data partition that can't be read is made anew only when the person asks to start over.
$open || { [ "$over" ] || exit 1; make_data; $open; }
[ ! "$over" ] || : >/run/ytre/start-over
if [ "$over" ] || [ -e "$own/start/first-start" ]; then
	sync
	mount -o remount,rw "$own/start"
	rm -rf "$own/start/first-start" "$own/start"/start-over*
fi
umount "$own/start"

system=/sysroot/data/system
mkdir -p "$system"
[ -e /sysroot/data/home ] || { cp -a /sysroot/home "$system/home" && mv "$system/home" /sysroot/data/home; }
[ -e "$system/systemd" ] || { cp -a /sysroot/var/lib/systemd "$system/new" && mv "$system/new" "$system/systemd"; }
[ -e "$system/networks" ] || mkdir -m 700 "$system/networks"
# A new data partition is a new computer. Its name on the network has an end of its own, so two of them there aren't taken
# for each other. One that was set up without it keeps the name people know.
if [ ! -s "$system/machine-id" ]; then
	id=$(tr -d - </proc/sys/kernel/random/uuid)
	echo "@HOST@-${id%"${id#????}"}" >"$system/hostname"
	echo "$id" >"$system/machine-id"
fi
for over in etc var; do
	mkdir -p "$own/$over/upper" "$own/$over/work"
	mount -t overlay -o "lowerdir=/sysroot/$over,upperdir=$own/$over/upper,workdir=$own/$over/work" "$over" "/sysroot/$over"
done
cat "$system/machine-id" >/sysroot/etc/machine-id
if [ -s "$system/hostname" ]; then
	name=$(cat "$system/hostname")
	echo "$name" >/sysroot/etc/hostname
	names=/sysroot/etc/NetworkManager/dnsmasq-shared.d/ytre.conf
	text=$(sed "s|/@HOST@|/$name|" "$names")
	echo "$text" >"$names"
fi
mount --bind /sysroot/data/home /sysroot/home
mount --bind "$system/networks" /sysroot/etc/NetworkManager/system-connections
mount --bind "$system/systemd" /sysroot/var/lib/systemd
