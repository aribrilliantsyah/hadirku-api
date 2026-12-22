FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata \
    && mkdir -p /var/lib/hadirku/uploads \
    && chown 65532:65532 /var/lib/hadirku/uploads
COPY --chmod=0555 bin/hadirku-linux-amd64 /usr/local/bin/hadirku
USER 65532:65532
WORKDIR /var/lib/hadirku
ENV LISTEN_ADDR=0.0.0.0:8080 \
    UPLOAD_DIR=/var/lib/hadirku/uploads
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/hadirku"]
CMD ["serve"]
