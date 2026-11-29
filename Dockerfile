############################
# STEP 1 build executable binary
############################
FROM golang:1.27-alpine AS builder
# Install git + SSL ca certificates.
# Git is required for fetching the dependencies.
# Ca-certificates is required to call HTTPS endpoints.
RUN apk update && apk add --no-cache git ca-certificates && update-ca-certificates
# Create appuser
ENV USER=appuser
ENV UID=10001
# See https://stackoverflow.com/a/55757473/12429735RUN 
RUN adduser \
    --disabled-password \
    --gecos "" \
    --home "/nonexistent" \
    --shell "/sbin/nologin" \
    --no-create-home \
    --uid "${UID}" \
    "${USER}"

WORKDIR $GOPATH/src/mypackage/myapp/
COPY . .

RUN go mod download && go mod verify
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /go/bin/app
# Empty directory for the embedded Dgraph database (owned by appuser in the final image).
RUN mkdir -p /data/dgraph

############################
# STEP 2 build a small image
############################
FROM scratch
# Import from builder.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/group /etc/group
# Copy our static executable
COPY --from=builder /go/bin/app /go/bin/app
COPY --from=builder --chown=appuser:appuser /data /data
COPY templates /templates/
COPY static /static/
# Use an unprivileged user.
USER appuser:appuser
ENV ROOT_PATH="/"
ENV STATIC_PATH="/"
ENV DGRAPH_DIR="/data/dgraph"
ENV LISTEN_PORT="9090"
# Mount persistent storage here, e.g. docker run -v rootsy-data:/data ...
VOLUME /data

EXPOSE 9090

ENTRYPOINT ["/go/bin/app"]
