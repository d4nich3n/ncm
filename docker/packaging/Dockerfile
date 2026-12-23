FROM ubuntu:24.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      ca-certificates iputils-ping dnsutils curl tzdata libcap2-bin \
    && if [ -n "$(getcap /usr/bin/ping)" ]; then setcap -r /usr/bin/ping; fi \
    && chmod u-s /usr/bin/ping \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 ncm \
    && useradd --uid 10001 --gid 10001 --no-create-home --shell /usr/sbin/nologin ncm \
    && install -d -o 10001 -g 10001 -m 0700 /var/lib/ncm \
    && install -d -o root -g 10001 -m 0750 /etc/ncm
COPY --chmod=0755 ncm /usr/local/bin/ncm
COPY licenses/ /usr/share/doc/ncm/licenses/
ENV TZ=Asia/Jakarta
USER 10001:10001
WORKDIR /etc/ncm
EXPOSE 8080
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/ncm","-docker","-config","/etc/ncm/config.json"]
