# PROTOTYPE: same build shape as the real image (static, FROM scratch).
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
ARG TAGS=nodynamic
# nodynamic: without it the purego libheif path makes the binary dynamically
# linked, and it no longer starts FROM scratch.
RUN CGO_ENABLED=0 go build -tags "$TAGS" -o /heicspike .
FROM scratch
COPY --from=builder /heicspike /heicspike
ENTRYPOINT ["/heicspike"]
