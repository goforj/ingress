FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum *.go ./
COPY internal ./internal
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /ingress .

FROM scratch AS ingress
LABEL org.opencontainers.image.source="https://github.com/goforj/ingress"
LABEL dev.goforj.ingress="go-v1"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /ingress /usr/local/bin/ingress
EXPOSE 80 443
STOPSIGNAL SIGQUIT
HEALTHCHECK --interval=10s --timeout=3s CMD ["/usr/local/bin/ingress","health"]
ENTRYPOINT ["/usr/local/bin/ingress"]
CMD ["serve"]
