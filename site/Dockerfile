# Two stages: Hugo builds the site, then nginx serves it. Dependabot keeps the pinned image digests current.

# Hugo needs Go to download its modules. The hugomods images that include Go ("exts") stopped
# at Hugo 0.154.5, with an npm too old for .npmrc, so Go comes from the official image.
FROM golang:1.27-alpine@sha256:eb61c3873c97416fff0116553fff65d67a3549f72e11d9758849a689cdd8b523 AS go

FROM hugomods/hugo:node-git-0.165.0@sha256:dc74bc8272a6f11e5d63146af1f7bc5b38fa666fe652e7678eebf9d9eee4ffad AS builder
COPY --from=go /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:$PATH

# Without it, the sitemap, RSS feed, manifest and redirect pages would point to the wrong host.
ARG HUGO_BASEURL
RUN if [ -z "$HUGO_BASEURL" ]; then \
      echo "HUGO_BASEURL is not set. Build with --build-arg HUGO_BASEURL=https://example.com (in Coolify: a Build Variable)." >&2; \
      exit 1; \
    fi
ENV HUGO_BASEURL=${HUGO_BASEURL}
ENV HUGO_CACHEDIR=/hugo_cache
WORKDIR /src

# Install the npm packages first, so Docker can reuse this step when only the content changes.
COPY package.json package-lock.json .npmrc ./
RUN npm ci --ignore-scripts

# The cache mounts keep the resized images and the Hugo modules between builds,
# so a deploy only processes new or changed images.
COPY . .
RUN --mount=type=cache,target=/src/resources/_gen \
    --mount=type=cache,target=/hugo_cache \
    npm run build

# The official alpine-slim image is about 6 MB; hugomods/hugo:nginx was about 60 MB.
FROM nginx:1.31-alpine-slim@sha256:4c734d33ee731135dc9f2349914a34551c920f4451fca8bb05bf5880eb9079e8
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY security-headers.conf /etc/nginx/security-headers.conf
COPY --from=builder /src/public /site
