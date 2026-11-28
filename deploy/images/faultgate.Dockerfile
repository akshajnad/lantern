# Binary is cross-compiled on the host (scripts/build-lantern-images.sh), so
# the image build needs no Go toolchain or module download.
FROM gcr.io/distroless/static-debian12:nonroot
COPY faultgate /faultgate
USER 65532:65532
ENTRYPOINT ["/faultgate"]
