# Start from a Golang image to compile the application
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS builder

# Set the Current Working Directory inside the container
WORKDIR /go/src/app

# Copy the source code into the container
COPY . .

# Build the Go app statically. Keep the tags the same as TAGS in the Makefile.
RUN CGO_ENABLED=0 GOOS=linux go build -tags "nodynamic wasm2go" -a -installsuffix cgo -o /tmp/dedupphoto .

# Start a new stage from scratch
FROM scratch

# Copy the binary from the builder stage
COPY --from=builder /tmp/dedupphoto /dedupphoto

# Command to run the executable with arguments
CMD ["/dedupphoto", "--folder", "/myfolder", "--dryrun=false", "--trashbin", "/mytrashbin"]