FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum *.go ./
COPY internal/transport ./internal/transport
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /ingress .

FROM scratch AS go-runtime
LABEL org.opencontainers.image.source="https://github.com/goforj/ingress"
LABEL dev.goforj.ingress="go-v1"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
ENV INGRESS_ENGINE=go
EXPOSE 80 443
STOPSIGNAL SIGQUIT
HEALTHCHECK --interval=10s --timeout=3s CMD ["/usr/local/bin/ingress","health"]
ENTRYPOINT ["/usr/local/bin/ingress"]
CMD ["serve"]

FROM build AS pooled-build
COPY pooled.work pooled.work.sum ./
COPY pooled ./pooled
RUN GOWORK=/src/pooled.work CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -overlay=pooled/overlay.json -tags pooled -trimpath -ldflags="-s -w" -o /ingress .

FROM go-runtime AS pooled
COPY --from=pooled-build /ingress /usr/local/bin/ingress

FROM nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce AS nginx
LABEL org.opencontainers.image.source="https://github.com/goforj/ingress"
COPY --from=build /ingress /usr/local/bin/ingress
EXPOSE 80 443
STOPSIGNAL SIGQUIT
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s CMD ["ingress","health"]
ENTRYPOINT ["ingress"]
CMD ["serve"]

# Keep plain Docker builds and release archives on the same standard Go server.
FROM go-runtime AS native
COPY --from=build /ingress /usr/local/bin/ingress
