# The image tool, Raspberry Pi's own, at one commit.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends sudo ca-certificates git genimage python3 >/dev/null \
	&& git init -q /opt/rpi-image-gen && cd /opt/rpi-image-gen \
	&& git fetch -q --depth 1 https://github.com/raspberrypi/rpi-image-gen.git 465677024ad3396144819fdb81646cce882af14f && git checkout -q FETCH_HEAD \
	&& ./install_deps.sh >/dev/null && rm -rf /var/lib/apt/lists \
	&& useradd -m builder && echo 'builder ALL=(ALL) NOPASSWD:ALL' >/etc/sudoers.d/builder && chown -R builder /opt/rpi-image-gen
USER builder
