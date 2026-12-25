#!/bin/sh
# SPDX-FileCopyrightText: (C) 2026 Ian Oliver
# SPDX-License-Identifier: BSD-3-Clause-Clear

#
# Builds the jane and tarzan deb packages for every supported architecture
# (#116). Run it in ./jane/etc/debbuild. The packages end up in
# /tmp/janedebbuild, gzipped:
#
#   jane_<version>_<arch>.deb       amd64, arm64, s390x (janeserver with
#                                   addjaneuser, jp_extract and jane-forensics)
#   tarzan_<version>_<arch>.deb     amd64, arm64, s390x, ppc64el, riscv64,
#                                   armel-armv5, armhf-armv6, armhf-armv7
#
# and two zips for Windows amd64 (#122), not gzipped:
#
#   jane_<version>_windows-amd64.zip, tarzan_<version>_windows-amd64.zip
#
# The binaries are built with the component Makefiles into
# ../../<component>/dist/linux-<target>/. See docs/compiling.md (architecture
# table) and docs/deb.md (which package for which machine).

set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

DEBBUILDDIR=`pwd`
REPO=$(cd ../.. && pwd)
TMPBASE=/tmp/janedebbuild

VERSIONNUMBER=$(tail -n 1 versions.txt)
VERSIONNUMBERCONTROL=${VERSIONNUMBER%% *}

# Targets: Debian architecture, or Debian architecture-armv<N> for 32-bit ARM.
JANE_TARGETS="amd64 arm64 s390x"
TARZAN_TARGETS="amd64 arm64 s390x ppc64el riscv64 armel-armv5 armhf-armv6 armhf-armv7"

echo "${GREEN}This file must be run in the ./jane/etc/debbuild directory${NC}"
echo "${GREEN} -- you are currently here:${RED} ${DEBBUILDDIR} ${NC}"
echo "${GREEN} -- we are building version number:${RED} ${VERSIONNUMBER} ${NC}"
echo "${GREEN} -- for pkg control version:${RED} ${VERSIONNUMBERCONTROL} ${NC}"
echo "${GREEN} -- jane, jp_extract and jane-forensics for:${RED} ${JANE_TARGETS} ${NC}"
echo "${GREEN} -- tarzan and jp for:${RED} ${TARZAN_TARGETS} ${NC}"

# debarch <target>: the Debian architecture of a target (armhf-armv6 -> armhf)
debarch() {
    echo "${1%%-*}"
}

# goarch <target> / goarm <target>: the Go GOARCH and GOARM of a target
goarch() {
    case "$1" in
        ppc64el) echo ppc64le ;;
        arm*-armv*) echo arm ;;
        *) echo "$1" ;;
    esac
}
goarm() {
    case "$1" in
        *-armv*) echo "${1##*-armv}" ;;
        *) echo "" ;;
    esac
}

# distdir <target>: where the Makefiles put the target's binaries
distdir() {
    case "$1" in
        *-armv*) echo "dist/linux-armv$(goarm "$1")" ;;
        *) echo "dist/linux-$(goarch "$1")" ;;
    esac
}

# build <component> <target>
build() {
    echo "${BLUE}Compiling $1 for $2${NC}"
    make -C "$REPO/$1" binary OS=linux ARCH="$(goarch "$2")" GOARM="$(goarm "$2")" \
        VERSION="$VERSIONNUMBER" OUT="$(distdir "$2")"
}

# control <base file> <target> <output>: the control file with Version and Architecture
control() {
    { grep -v '^Architecture:' "$1"; echo "Architecture: $(debarch "$2")"; echo "Version: $VERSIONNUMBERCONTROL"; } > "$3"
}

# maintainer <package tree> <jane|tarzan>: control scripts and conffiles
maintainer() {
    for s in postinst prerm preinst postrm; do
        cp "${s}_$2" "$1/DEBIAN/$s"
        chmod 755 "$1/DEBIAN/$s"
    done
    cp "conffiles_$2" "$1/DEBIAN/conffiles"
}

# first remove any temporary build directories and earlier binaries
echo "${BLUE}Removing previous builds${NC}"
rm -rf ${TMPBASE}
mkdir -p ${TMPBASE}
for c in janeserver extractor forensics tarzan provisioner; do rm -rf "$REPO/$c/dist"; done

# module housekeeping once per component, not per target
for c in janeserver extractor forensics tarzan provisioner; do
    echo "${BLUE}Checking modules and formatting of $c${NC}"
    make -C "$REPO/$c" libs fmt
done

# ---------------------------------------------------------------- jane
for t in $JANE_TARGETS; do
    build janeserver "$t"
    build extractor "$t"
    build forensics "$t"
    JANEBASE=$TMPBASE/jane-$t
    BIN=$REPO/janeserver/$(distdir "$t")

    mkdir -p $JANEBASE/DEBIAN $JANEBASE/opt/jane $JANEBASE/var/log/jane $JANEBASE/etc/opt/jane \
        $JANEBASE/lib/systemd/system $JANEBASE/usr/share/doc/janeattestationengine/skeletons

    cp $BIN/janeserver $JANEBASE/opt/jane
    cp ../addjaneuser/addjaneuser $JANEBASE/opt/jane/addjaneuser
    cp ../addjaneuser/README.md $JANEBASE/usr/share/doc/janeattestationengine/addjaneuser.md
    cp $REPO/extractor/$(distdir "$t")/jp_extract $JANEBASE/opt/jane/jp_extract
    cp $REPO/docs/jp_extract.md $JANEBASE/usr/share/doc/janeattestationengine/jp_extract.md
    cp $REPO/forensics/$(distdir "$t")/jane-forensics $JANEBASE/opt/jane/jane-forensics
    cp $REPO/docs/jane-forensics.md $JANEBASE/usr/share/doc/janeattestationengine/jane-forensics.md
    # the example provisioning files (jp skeletons, #125), as in every distribution
    cp $REPO/provisioner/skeleton/*.yaml $JANEBASE/usr/share/doc/janeattestationengine/skeletons/

    # the licence and the notices of the code in the binaries
    cp $REPO/LICENSE $JANEBASE/usr/share/doc/janeattestationengine/copyright
    cp $REPO/THIRD-PARTY-LICENSES.txt $JANEBASE/usr/share/doc/janeattestationengine/THIRD-PARTY-LICENSES.txt

    cp config.yaml $JANEBASE/etc/opt/jane/config.yaml
    cp REPLACE_ME.key $JANEBASE/etc/opt/jane/REPLACE_ME.key
    cp REPLACE_ME.crt $JANEBASE/etc/opt/jane/REPLACE_ME.crt
    # Backup copy of the standard intents matching this version (#67)
    cp ../standardintents/standardintents.json $JANEBASE/etc/opt/jane/standardintents.json
    # and of the standard opaque objects (#102)
    cp ../standardobjects/standardobjects.json $JANEBASE/etc/opt/jane/standardobjects.json
    cp jane.env $JANEBASE/etc/opt/jane/jane.env
    cp jane.service $JANEBASE/lib/systemd/system/jane.service

    # Modes in the package itself, so that secrets are never world-readable, not
    # even between unpacking and postinst (which then sets the jane group).
    chmod 751 $JANEBASE/etc/opt/jane
    chmod 750 $JANEBASE/var/log/jane
    chmod 755 $JANEBASE/opt/jane/janeserver $JANEBASE/opt/jane/addjaneuser $JANEBASE/opt/jane/jp_extract $JANEBASE/opt/jane/jane-forensics
    chmod 640 $JANEBASE/etc/opt/jane/config.yaml $JANEBASE/etc/opt/jane/REPLACE_ME.key $JANEBASE/etc/opt/jane/jane.env
    chmod 644 $JANEBASE/etc/opt/jane/REPLACE_ME.crt $JANEBASE/etc/opt/jane/standardintents.json $JANEBASE/etc/opt/jane/standardobjects.json
    chmod 644 $JANEBASE/lib/systemd/system/jane.service $JANEBASE/usr/share/doc/janeattestationengine/*.md \
        $JANEBASE/usr/share/doc/janeattestationengine/copyright $JANEBASE/usr/share/doc/janeattestationengine/THIRD-PARTY-LICENSES.txt \
        $JANEBASE/usr/share/doc/janeattestationengine/skeletons/*.yaml

    control control_jane_base "$t" $JANEBASE/DEBIAN/control
    maintainer $JANEBASE jane

    DEB=$TMPBASE/jane_${VERSIONNUMBERCONTROL}_${t}.deb
    echo "${BLUE}Building Debian package $DEB${NC}"
    dpkg-deb --root-owner-group --build $JANEBASE $DEB
done

# ---------------------------------------------------------------- tarzan (with jp)
for t in $TARZAN_TARGETS; do
    build tarzan "$t"
    build provisioner "$t"
    TARZANBASE=$TMPBASE/tarzan-$t

    mkdir -p $TARZANBASE/DEBIAN $TARZANBASE/opt/jane $TARZANBASE/lib/systemd/system $TARZANBASE/etc/opt/jane \
        $TARZANBASE/usr/share/doc/tarzantrustagent/skeletons

    cp $REPO/tarzan/$(distdir "$t")/tarzan $TARZANBASE/opt/jane
    cp $REPO/provisioner/$(distdir "$t")/jp $TARZANBASE/opt/jane

    cp tarzan.service $TARZANBASE/lib/systemd/system/tarzan.service
    # the jp skeletons (#125): full.yaml is the example, all of them are docs
    cp $REPO/provisioner/skeleton/full.yaml $TARZANBASE/etc/opt/jane/provisioning.yaml.example
    cp $REPO/provisioner/skeleton/*.yaml $TARZANBASE/usr/share/doc/tarzantrustagent/skeletons/
    cp tarzan.env $TARZANBASE/etc/opt/jane/tarzan.env
    # the licence and the notices of the code in the binaries
    cp $REPO/LICENSE $TARZANBASE/usr/share/doc/tarzantrustagent/copyright
    cp $REPO/THIRD-PARTY-LICENSES.txt $TARZANBASE/usr/share/doc/tarzantrustagent/THIRD-PARTY-LICENSES.txt

    chmod 755 $TARZANBASE/opt/jane/tarzan $TARZANBASE/opt/jane/jp
    chmod 600 $TARZANBASE/etc/opt/jane/tarzan.env
    chmod 644 $TARZANBASE/etc/opt/jane/provisioning.yaml.example $TARZANBASE/usr/share/doc/tarzantrustagent/skeletons/*.yaml
    chmod 644 $TARZANBASE/lib/systemd/system/tarzan.service \
        $TARZANBASE/usr/share/doc/tarzantrustagent/copyright $TARZANBASE/usr/share/doc/tarzantrustagent/THIRD-PARTY-LICENSES.txt

    control control_tarzan_base "$t" $TARZANBASE/DEBIAN/control
    maintainer $TARZANBASE tarzan

    DEB=$TMPBASE/tarzan_${VERSIONNUMBERCONTROL}_${t}.deb
    echo "${BLUE}Building Debian package $DEB${NC}"
    dpkg-deb --root-owner-group --build $TARZANBASE $DEB
done

# ---------------------------------------------------------------- Windows amd64 zips (#122)
# Same programs and configuration files as the packages; no installer.
for c in janeserver extractor forensics tarzan provisioner; do
    echo "${BLUE}Compiling $c for Windows amd64${NC}"
    make -C "$REPO/$c" binary OS=windows ARCH=amd64 VERSION="$VERSIONNUMBER" OUT=dist/windows-amd64
done

WINJANE=$TMPBASE/jane-windows-amd64
mkdir -p $WINJANE
cp $REPO/janeserver/dist/windows-amd64/janeserver.exe $WINJANE/
cp ../addjaneuser/addjaneuser $WINJANE/
cp ../addjaneuser/README.md $WINJANE/addjaneuser.md
cp $REPO/extractor/dist/windows-amd64/jp_extract.exe $WINJANE/
cp $REPO/docs/jp_extract.md $WINJANE/jp_extract.md
cp $REPO/forensics/dist/windows-amd64/jane-forensics.exe $WINJANE/
cp $REPO/docs/jane-forensics.md $WINJANE/jane-forensics.md
cp config.yaml jane.env REPLACE_ME.crt REPLACE_ME.key $WINJANE/
cp ../standardintents/standardintents.json ../standardobjects/standardobjects.json $WINJANE/
cp windows/jane-WINDOWS.txt $WINJANE/WINDOWS.txt
cp $REPO/LICENSE $WINJANE/LICENSE.txt
cp $REPO/THIRD-PARTY-LICENSES.txt $WINJANE/
mkdir -p $WINJANE/skeletons
cp $REPO/provisioner/skeleton/*.yaml $WINJANE/skeletons/

WINTARZAN=$TMPBASE/tarzan-windows-amd64
mkdir -p $WINTARZAN
cp $REPO/tarzan/dist/windows-amd64/tarzan.exe $REPO/provisioner/dist/windows-amd64/jp.exe $WINTARZAN/
cp tarzan.env $WINTARZAN/
cp $REPO/provisioner/skeleton/full.yaml $WINTARZAN/provisioning.yaml.example
mkdir -p $WINTARZAN/skeletons
cp $REPO/provisioner/skeleton/*.yaml $WINTARZAN/skeletons/
cp windows/tarzan-WINDOWS.txt $WINTARZAN/WINDOWS.txt
cp $REPO/LICENSE $WINTARZAN/LICENSE.txt
cp $REPO/THIRD-PARTY-LICENSES.txt $WINTARZAN/

# zip with Python's standard library, so no zip tool is needed
(cd $WINJANE && python3 -m zipfile -c $TMPBASE/jane_${VERSIONNUMBERCONTROL}_windows-amd64.zip *)
(cd $WINTARZAN && python3 -m zipfile -c $TMPBASE/tarzan_${VERSIONNUMBERCONTROL}_windows-amd64.zip *)

echo "${BLUE}Build complete${NC}"
cd $TMPBASE

# Not used any more (#116); kept for reference.
#echo "${BLUE}Attempting to build rpms with alien if installed${NC}"
#for d in *.deb; do alien -r -c -v $d; done
#ls -l *.rpm
#echo "${BLUE}Linting with lintian if installed${NC}"
#for d in *.deb; do lintian $d; done

ls -l *.deb
gzip -f *.deb
#gzip *.rpm

echo "${BLUE}Listing files${NC}"
ls -l $TMPBASE/*.gz $TMPBASE/*.zip

#Completion
echo "${BLUE}Complete${NC}"
