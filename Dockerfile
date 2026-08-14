FROM golang:1.26.6-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY src ./src
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/argentdtl ./cmd/argentdtl

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/argentdtl /usr/local/bin/argentdtl
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/argentdtl"]
CMD ["--help"]
