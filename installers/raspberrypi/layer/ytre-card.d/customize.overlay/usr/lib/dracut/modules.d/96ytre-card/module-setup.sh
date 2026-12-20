#!/bin/bash
check() { return 0; }
depends() { echo "systemd udev-rules"; }
installkernel() { hostonly='' instmods overlay ext4 vfat nls_cp437 nls_ascii nls_iso8859-1; }
install() {
	inst_multiple sfdisk partx mkfs.ext4 e2fsck mount umount readlink cat cp mv rm sed tr sync mkdir udevadm
	inst_script "$moddir/ytre-card.sh" /usr/libexec/ytre-card
	inst_simple "$moddir/ytre-card.service" "$systemdsystemunitdir/ytre-card.service"
	inst_simple /etc/mke2fs.conf
	$SYSTEMCTL -q --root "$initdir" add-wants initrd-fs.target ytre-card.service
}
