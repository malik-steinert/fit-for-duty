# Builds the image with Docker, for those who want to build it themselves:
#   docker build -t fit-for-duty .
# The published image is made by deploy/image.py, which needs no Docker and gives the same bytes for the same
# source. Both put the same files and the same settings into the image; a test keeps them alike.
# The first two stages run on the machine that builds, and Go compiles for the platform that was asked for.

FROM --platform=$BUILDPLATFORM docker.io/library/node:26-alpine AS ui
WORKDIR /src/ui
COPY ui/package.json ui/package-lock.json ui/.npmrc ./
RUN npm ci --ignore-scripts --no-fund --no-audit
COPY ui/ ./
# Writes the interface to /src/internal/app/dist, where the Go package embeds it.
RUN npm run build

FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27-alpine AS build
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal/ internal/
COPY --from=ui /src/internal/app/dist/ internal/app/dist/
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /image/fit-for-duty .
# Everything the image holds besides the program: its folder for data, the certificates to reach an AI service or a
# database over TLS, and the licences.
COPY LICENSE THIRD_PARTY_LICENSES.md /image/licenses/
RUN mkdir -p /image/config /image/etc/ssl/certs && cp /etc/ssl/certs/ca-certificates.crt /image/etc/ssl/certs/

# Nothing but the program: no shell, no package manager. It starts as root to take over /config and continues as
# PUID:PGID, see internal/app/droproot.go.
FROM scratch
COPY --from=build /image/ /
ENV FFD_ADDR=:8080 FFD_DB_PATH=/config/fit-for-duty.db PUID=1000 PGID=1000 TZ=Etc/UTC
WORKDIR /config
VOLUME /config
EXPOSE 8080
LABEL org.opencontainers.image.source="https://github.com/malik-steinert/fit-for-duty" org.opencontainers.image.licenses="AGPL-3.0-only"
ENTRYPOINT ["/fit-for-duty"]
