# Built on the Pi itself, so the image comes out arm64 with no cross-compiling.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/space-map . \
 && mkdir /out/cache

# distroless/static has the CA bundle the feeds need over HTTPS, and no shell.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/space-map /space-map
# A named volume takes this directory's owner on first mount, so the cache is writable.
COPY --from=build --chown=65532:65532 /out/cache /cache
ENTRYPOINT ["/space-map", "-cache", "/cache"]
CMD ["-listen", ":59453"]
