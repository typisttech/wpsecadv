FROM docker.io/library/golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .
RUN go generate ./internal/advisory

ARG MOD_TIME
ARG REVISION
RUN CGO_ENABLED=0 go build \
    -ldflags "-s -w -X main.ModTime=${MOD_TIME} -X main.Revision=${REVISION}" \
    -o /app/bin/serve ./cmd/serve

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime

ENV ADVISORIES_DIR=/app/assets/advisories

COPY --from=build /app/bin/serve /app/bin/serve
COPY --from=build /app/assets/advisories /app/assets/advisories

ENTRYPOINT ["/app/bin/serve"]

# Keep port metadata on the published image, not the private E2E build target.
FROM runtime
EXPOSE 8080
