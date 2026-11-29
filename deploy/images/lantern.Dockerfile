# Lantern investigator for Cloud Run (`lantern serve`). The binary is
# cross-compiled outside the image (scripts/cloud-image.sh), so no toolchain
# or emulation is needed.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY lantern /app/lantern
COPY config /app/config
USER nonroot
ENTRYPOINT ["/app/lantern"]
CMD ["serve"]
