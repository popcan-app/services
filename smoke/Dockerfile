ARG BASE=ghcr.io/popcan-app/device:16@sha256:dd2b8b2ee12aab03c48c626fa56d02209292bb5fcf34378590896eb6df7115bc
FROM ${BASE}
COPY --chown=0:0 --chmod=u=rwX,go=rX rootfs/ /system/
COPY --chown=0:0 --chmod=u=rwX,go=rX product.prop /system/product/etc/build.prop
